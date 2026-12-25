#!/usr/bin/env python3
"""Blocks actions the project rules forbid. Exit code 2 stops the tool call."""
import fnmatch, json, os, re, shlex, subprocess, sys

PROTECTED = ("main", "qa")
BOUNDARIES = ".claude/boundaries.json"
QA = "refs/remotes/origin/qa"
# git commands after which a push in the same shell command would publish commits that do not exist yet
MOVES_HEAD = ("switch", "checkout", "commit", "merge", "cherry-pick", "revert", "am", "rebase", "pull", "reset")
QUOTED = r"""(?:"(?:[^"\\]|\\.)*"|'[^']*')"""
WORD = r"(?:(?:" + QUOTED + r"|[^\s\"'])+|\S+)"  # also with a quoted part, as in a='b c'
HEREDOC = re.compile(r"(?<!<)<<-?\s*[\"']?(\w+)")
PROSE = re.compile(r"(?s)(\s(?:-\w*m|--message|-t|--title|-b|--body))[ =]*" + QUOTED)  # a commit message or PR text
CD = re.compile(r"\s*(?:(?:\w+=\S*|if|then|do|!|\{)\s+)*(cd|pushd|popd)\b\s*(?:--\s+)?(" + WORD + r")?")
GIT = re.compile(r"(?:^|[\s\"'/])git((?:\s+(?:-[Cc]|--git-dir|--work-tree)\s+" + WORD + r"|\s+-\S+)*)\s+(?!git\s)([a-z][\w-]*)(.*)")
GH_PR = re.compile(r"(?:^|[\s\"'/])gh\s(?:.*\s)?pr\s(?:.*\s)?(?:create|new)\b(.*)")

def crash(kind, err, tb):
    # Any other exit code than 2 lets the tool call through, so an unexpected error must end here.
    print(f"Blocked: the project guard failed ({kind.__name__}: {err}). Tell Cris.", file=sys.stderr, flush=True)
    os._exit(2)

sys.excepthook = crash

def block(reason):
    print(f"Blocked by project rules: {reason}", file=sys.stderr)
    sys.exit(2)

def git(cwd, *args):
    r = subprocess.run(["git", "-C", cwd, *args], capture_output=True, text=True)
    return r.stdout.strip()

def must(cwd, *args, ok=(0,)):
    """Like git(), but an error blocks: a check that could not run is not a pass."""
    r = subprocess.run(["git", "-C", cwd, *args], capture_output=True, text=True)
    if r.returncode not in ok:
        block(f"cannot check this command, git {args[0]} failed in {cwd}: {r.stderr.strip()[:300]}")
    return r.stdout

def names(cwd, *args):
    """File names, from the top of the repository, printed by a git command that takes -z."""
    return {n for n in must(cwd, *args).split("\0") if n}

def outside(rel, branch, units):
    """Why this branch may not change this file, or None if it may."""
    units = {u: v for u, v in units.items() if v.get("branch")}
    # exact branch match wins; otherwise the longest entry whose branch ends in "*" and is a prefix of ours
    exact = [u for u, v in units.items() if v["branch"] == branch]
    pre = sorted((u for u, v in units.items() if v["branch"].endswith("*") and branch.startswith(v["branch"][:-1])),
                 key=lambda u: -len(units[u]["branch"]))
    unit = (exact + pre or [None])[0]
    if unit is None:
        if rel.startswith("rpi/"):
            return None
        return (f"branch '{branch or '(no branch)'}' has no entry in {BOUNDARIES}, so only rpi/ is editable. "
                f"Add an entry for it to {BOUNDARIES} (ask Cris), then retry. Tried: {rel}")
    rule = units[unit]
    match = lambda p: p == "*" or rel == p or (p.endswith("/") and rel.startswith(p))
    if any(match(p) for p in rule.get("deny", [])) or not any(match(p) for p in rule.get("allow", [])):
        return f"{rel} is outside {unit}'s files: {rule.get('allow', [])}. Stop and ask Cris if the contract must change."
    return None

def git_calls(cmd, cwd):
    """The git and `gh pr create` calls named in a shell command, as (folder, name, rest of the text).

    This is not a shell parser. It cuts the text at ; & | ( ) ` and line ends, quoted or not, so that a quote it
    misreads cannot hide a call. The price is a needless check when a text only mentions git, and that check looks
    at real files, so it passes on a clean branch. The folder is None when only the shell can know it."""
    lines, kept, end = cmd.replace("\\\n", " ").split("\n"), [], None
    known = {line.strip() for line in lines}
    for line in lines:  # leave out heredoc text, unless a shell runs it
        if end is None:
            kept.append(line)
            tag = HEREDOC.search(line)
            if tag and tag[1] in known and not re.search(r"(?<!\.)\b(ba|z)?sh\b", line):
                end = tag[1]
        elif line.strip() == end:
            end = None
    text = PROSE.sub(r"\1 ", "\n".join(kept))
    text = re.sub(r'"?\$\(git rev-parse --show-toplevel\)"?', ".", text)
    text = re.sub(r'"?\$\(git (?:branch --show-current|rev-parse --abbrev-ref HEAD)\)"?', "HEAD", text)
    calls, folder, before, outer = [], cwd, cwd, []
    parts = re.split(r"([;\n|&()`]+)", text) + [""]
    for part, cut in zip(parts[::2], parts[1::2]):
        cd, git_call, pr = CD.match(part), GIT.search(part), GH_PR.search(part)
        if cd:
            back = cd[1] == "popd" or cd[2] == "-"
            folder, before = before if back else into(folder, cd[2] or "~"), folder
        elif re.search(r"sh\s+-\w+\s+[\"']\s*cd\b", part):
            folder = None  # `bash -c "cd ..."`: where that cd ends cannot be told
        elif re.match(r"\s*(#|(echo|printf|grep|rg)\b)", part):
            pass
        elif pr:
            calls.append((folder, "pr", pr[1]))
        elif git_call:
            where = folder
            if re.search(r"--git-dir|--work-tree|\bGIT_(DIR|WORK_TREE|INDEX_FILE)=", part):
                where = None
            for target in re.findall(r"\s-C\s+(" + WORD + ")", git_call[1]):
                where = into(where, target)
            # drop a comment or a redirect at the end
            calls.append((where, git_call[2], re.split(r"\s#|\s?\d*>", git_call[3])[0]))
        for c in cut:
            if c == "(":
                outer.append(folder)
            elif c == ")" and outer:
                folder = outer.pop()
    return calls

def into(folder, target):
    target = os.path.expanduser(os.path.expandvars(target.strip("\"'")))
    return None if folder is None or re.search(r"[$`]", target) else os.path.join(folder, target)

def words(rest):
    """The arguments that are not options."""
    found = (a or b or c.strip("\"'") for a, b, c in re.findall(r"\"([^\"]*)\"|'([^']*)'|(\S+)", rest))
    return [w for w in found if w and not w.startswith("-")]

def checkout_at(folder):
    """(top folder, branch, is it this project) or None if the folder is no git checkout yet."""
    where = ("rev-parse", "--path-format=absolute", "--git-common-dir")
    found = git(folder, *where, "--show-toplevel").split("\n") if folder else []
    if len(found) != 2:
        return None
    common, top = found
    ours = common == git(cwd, *where) or any(git(top, "ls-tree", ref, BOUNDARIES) for ref in ("HEAD", QA))
    return top, git(top, "branch", "--show-current"), ours

def judge(files, top, branch, what, fix):
    """Blocks if one of the files is not on the branch's list. The list is the one in origin/qa, never the
    branch's own copy, so a branch cannot widen itself: an entry counts once Cris has merged it."""
    units = json.loads(must(top, "show", f"{QA}:{BOUNDARIES}"))
    bad = {f: why for f in sorted(files) if (why := outside(f, branch, units))}
    if bad:
        block(f"this {what} has files that branch '{branch or '(no branch)'}' may not change: "
              f"{', '.join(list(bad)[:10])}. {fix} "
              f"Only the list in origin/qa counts (git fetch gets the latest). {next(iter(bad.values()))}")

def check_commit(folder, rest, earlier):
    """An early warning. It looks at the files git sees as changed now, before the command runs. What it cannot
    see (a file changed later in the same command, a folder that does not exist yet) is left to check_published."""
    here = checkout_at(folder)
    if here is None or not here[2]:
        return
    top, branch, _ = here
    if branch in PROTECTED:
        block(f"never commit or merge directly on {branch}. Use a feature, fix or chore branch.")
    if moved(earlier, ("switch", "checkout")):
        block("run the branch switch and the commit as two commands, so the files are checked for the right branch.")
    base = "HEAD"
    if git(top, "rev-parse", "-q", "--verify", "MERGE_HEAD"):
        # Finishing a merge: compare with what git merges by itself, so only edits made by hand count.
        base = must(top, "merge-tree", "--write-tree", "HEAD", "MERGE_HEAD", ok=(0, 1)).split("\n")[0]
    changed = ("diff", "--no-relative", "--no-renames", "--name-only", "-z")
    files, staged = set(), names(top, *changed, "--cached", base)
    tracked = names(top, *changed, base)
    new = names(top, "ls-files", "--others", "--exclude-standard", "-z")
    for place, sub, args in earlier + [(folder, "commit", rest)]:
        named = words(args)
        if sub == "commit":
            known = tracked
            everything = re.search(r"\s(-(?!u)[a-zA-Z]*a|--all(\s|$))", args)
        elif sub in ("add", "stage", "rm", "mv") and (checkout_at(place) or [None])[0] == top:
            known = tracked if re.search(r"\s(-u|--update)\b", args) else tracked | new
            if sub in ("rm", "mv"):
                known = names(top, "ls-files", "-z")
            everything = not named
        else:
            continue
        if everything:
            files |= known
        for word in named:
            full = os.path.normpath(os.path.join(os.path.realpath(place), word))
            rel = os.path.relpath(full, os.path.realpath(top))
            hits = {f for f in known if rel == "." or fnmatch.fnmatchcase(f, rel) or f.startswith(rel + "/")}
            # `git add web/new.ts`: count the file even if an earlier part of this command has yet to write it
            literal = sub != "commit" and not hits and not os.path.isdir(full) and not re.search(r"[$*?\[{]|^:", word)
            files |= {rel} if literal else hits
            if sub == "commit" and hits:
                staged = set()  # `git commit <path>` leaves the other staged files out
    files |= staged
    judge(files, top, branch, "commit", "Take them out with git restore --staged, in a command of its own.")

def moved(earlier, subs):
    """Whether an earlier part of the command moves the branch. `git checkout -- file` does not."""
    return any(sub in subs and not (sub == "checkout" and re.search(r"\s--\s", rest)) for _, sub, rest in earlier)

def check_published(folder, name, earlier):
    """The real check, for a push or a new pull request: what the branch changed since it left origin/qa.
    It reads commits, not shell text, and anything it cannot find out blocks."""
    here = checkout_at(folder)
    if here is None:
        block("cannot tell which checkout this publishes. Write the folder out: git -C /full/path push ...")
    top, branch, ours = here
    if not ours:
        return
    if name == "HEAD" and branch in PROTECTED:
        block("never push to main or qa. Open a PR into qa, and Cris merges it.")
    if moved(earlier, MOVES_HEAD):
        block("run the commit (or merge, switch, reset) and the push as two commands, so the new commit can be checked.")
    ref, short = name, name.removeprefix("refs/heads/")
    for known in ("refs/heads/" + short, "refs/remotes/origin/" + short):
        if name != "HEAD" and git(top, "rev-parse", "-q", "--verify", known):
            ref, branch = known, short
            break
    tip = git(top, "rev-parse", "-q", "--verify", ref + "^{commit}")
    if not tip:
        block(f"cannot find '{name}' to check it before it is published. Write the branch name out, or use HEAD.")
    # What the pull request would show ...
    files = set()
    for base in must(top, "merge-base", "--all", QA, tip).split():
        files |= names(top, "diff", "--no-relative", "--no-renames", "--name-only", "-z", base, tip)
    # ... minus what comes from a branch below: one on origin that is wholly inside this one. A branch above, or
    # one that has moved on, also shares commits, but git cannot say whose they are, so those count as ours.
    # In a merge, only what differs from git's automatic result counts.
    if files:
        refs = must(top, "for-each-ref", f"--merged={tip}", "--format=%(objectname) %(refname)", "refs/remotes/origin")
        below = [r for sha, r in (line.split(" ") for line in refs.splitlines())
                 if sha != tip and r != f"refs/remotes/origin/{branch}"]
        files &= names(top, "log", "--remerge-diff", "--no-relative", "--no-renames", "--name-only", "-z", "--format=",
                       tip, "--not", QA, *below)
    judge(files, top, branch, "branch", "Undo them with git revert. If they belong to a branch below this one, "
          "push that branch first, or merge its latest version from origin into this one.")

def check_push(folder, rest, earlier):
    if re.search(r"\s(-d|--delete)\b", rest):
        return
    rest = re.sub(r"\s(-o|--push-option)\s+\S+", "", rest)
    for ref in words(rest)[1:] or ["HEAD"]:  # the first word is the remote
        if not re.match(r":.", ref):  # ":name" deletes a remote branch
            name = ref.lstrip("+").split(":")[0]
            check_published(folder, "HEAD" if name == "@" else name, earlier)

def check_pr(folder, rest, earlier):
    head = re.search(r"\s(?:-H|--head)[\s=]+(\S+)", rest)
    check_published(folder, head[1].strip("\"'").split(":")[-1] if head else "HEAD", earlier)

def push_targets(part):
    """Destination branch names of a `git push` command, or None if it is not one."""
    try:
        toks = shlex.split(part)
    except ValueError:
        toks = part.split()
    if "git" not in toks:
        return None
    g = toks.index("git")
    if "push" not in toks[g:]:
        return None
    args = toks[toks.index("push", g) + 1:]
    if any(a in ("--mirror", "--all", "--branches") for a in args):
        return list(PROTECTED)
    refs = [a for a in args if not a.startswith("-")][1:]  # the first one is the remote
    return [r.split(":")[-1].lstrip("+").removeprefix("refs/heads/") for r in refs] or ["HEAD"]

data = json.load(sys.stdin)
tool, inp, cwd = data.get("tool_name"), data.get("tool_input", {}), data.get("cwd") or os.getcwd()
branch, root = git(cwd, "branch", "--show-current"), git(cwd, "rev-parse", "--show-toplevel")

if tool == "Bash":
    for part in re.split(r"&&|\|\||;|\n", inp.get("command", "")):
        if re.search(r"\bgit\b.*\bpush\b.*\bmain\b", part):
            block("never push to main. Open a PR from qa, and Cris merges it.")
        targets = push_targets(part)
        if targets is not None and any(t in PROTECTED or (t == "HEAD" and branch in PROTECTED) for t in targets):
            block("never push to main or qa. Open a PR into qa, and Cris merges it.")
        if re.search(r"\bgh\s+api\b.*(/merges?(?![\w-])|mergePullRequest)", part):
            block("Cris merges pull requests. No merge calls through gh api.")
        if re.search(r"\bgit\b.*\b(commit|merge)\b", part) and branch in ("main", "qa"):
            block(f"never commit or merge directly on {branch}. Use a feature, fix or chore branch.")
        if re.search(r"\bgh\s+pr\s+merge\b", part):
            block("Cris merges pull requests.")
        if re.search(r"\bgit\s+add\b.*(?<![\w.])\.env(?![\w.])", part):
            block("never commit .env.")
    # The shell can change any file, so the branch's list is checked where changes leave it: commit, push, PR.
    calls = git_calls(inp.get("command", ""), cwd)
    for i, (folder, sub, rest) in enumerate(calls):
        if sub == "merge" and (here := checkout_at(folder)) and here[2] and here[1] in PROTECTED:
            block(f"never commit or merge directly on {here[1]}. Use a feature, fix or chore branch.")
        check = {"commit": check_commit, "push": check_push, "pr": check_pr}.get(sub)
        if check:
            check(folder, rest, calls[:i])
    sys.exit(0)

if tool in ("Edit", "Write", "MultiEdit", "NotebookEdit") and root:
    path = inp.get("file_path") or inp.get("notebook_path", "")
    rel = os.path.relpath(os.path.realpath(os.path.join(cwd, path)), os.path.realpath(root))
    if rel.startswith(".."):
        sys.exit(0)
    try:
        units = json.load(open(os.path.join(root, ".claude", "boundaries.json")))
    except OSError:
        units = {}
    except ValueError:
        block(".claude/boundaries.json is not valid JSON. Fix it before editing.")
    why = outside(rel, branch, units)
    if why:
        block(why)
sys.exit(0)
