#!/usr/bin/env python3
"""Blocks actions the project rules forbid. Exit code 2 stops the tool call."""
import json, os, re, shlex, subprocess, sys

PROTECTED = ("main", "qa")
BOUNDARIES = ".claude/boundaries.json"
QA = "refs/remotes/origin/qa"
# git commands that change which commit or branch a later command in the same line works on
MOVES_BRANCH = {"switch", "checkout"}
MOVES_HEAD = MOVES_BRANCH | {"commit", "merge", "cherry-pick", "revert", "am", "rebase", "pull", "reset"}
COMMIT_VALUES = {"--message", "--file", "--reuse-message", "--reedit-message", "--author", "--date", "--template",
                 "--trailer", "--cleanup", "--fixup", "--squash"}  # options followed by a separate value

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
    # exact branch match wins; otherwise the longest entry whose branch ends in "*" and is a prefix of ours
    exact = [u for u, v in units.items() if v["branch"] == branch]
    pre = sorted((u for u, v in units.items() if v["branch"].endswith("*") and branch.startswith(v["branch"][:-1])),
                 key=lambda u: -len(units[u]["branch"]))
    unit = (exact + pre or [None])[0]
    if unit is None:
        if rel.startswith("rpi/"):
            return None
        return (f"branch '{branch}' has no entry in {BOUNDARIES}, so only rpi/ is editable. "
                f"Add an entry for it to {BOUNDARIES} (ask Cris), then retry. Tried: {rel}")
    rule = units[unit]
    match = lambda p: p == "*" or rel == p or (p.endswith("/") and rel.startswith(p))
    if any(match(p) for p in rule.get("deny", [])) or not any(match(p) for p in rule["allow"]):
        return f"{rel} is outside {unit}'s files: {rule['allow']}. Stop and ask Cris if the contract must change."
    return None

def move(cwd, target):
    """The folder after `cd target`, or None if it cannot be known before the shell runs."""
    target = os.path.expanduser(os.path.expandvars(target))
    return None if cwd is None or target == "-" or re.search(r"[$`]", target) else os.path.join(cwd, target)

def operations(cmd, cwd):
    """The git and `gh pr create` calls in a shell command, as (folder, name, arguments)."""
    cmd = re.sub(r"(?s)((?<!<)<<-?\s*(['\"]?)(\w+)\2[^\n]*\n)(?:.*?\n)?[ \t]*\3(?=\s|$)", r"\1", cmd)  # heredoc text
    cmd = cmd.replace("\\\n", " ")
    for text in (cmd, re.sub(r"(?m)^\s*#.*$", "", cmd)):  # an apostrophe in a comment looks like an open quote
        lex = shlex.shlex(text, posix=True, punctuation_chars="();<>|&\n")
        lex.whitespace, lex.whitespace_split, lex.commenters = " \t\r", True, ""
        try:
            toks = list(lex)
            break
        except ValueError:
            toks = None
    if toks is None:
        if re.search(r"(?s)\bgit\b.*\b(commit|push)\b|\bgh\b.*\bpr\b", cmd):
            block("cannot read the quotes in this command. Run the git part on its own.")
        return []
    ops, seg, folders, it = [], [], [], iter(toks + ["\n"])
    for tok in it:
        if set(tok) <= set("<>&") and set(tok) & set("<>"):  # a redirect: drop "2" before it and the file after it
            if seg and seg[-1].isdigit():
                seg.pop()
            next(it, None)
            continue
        if not tok or not set(tok) <= set("();<>|&\n"):
            seg.append(tok)
            continue
        found, cwd = read_segment(seg, cwd)
        ops, seg = ops + found, []
        for c in tok:
            if c == "(":
                folders.append(cwd)
            elif c == ")" and folders:
                cwd = folders.pop()
    return ops

def read_segment(seg, cwd):
    """The operations in one simple command, and the folder the next one starts in."""
    tools = [os.path.basename(t) for t in seg]
    words = [t for t in seg if not re.match(r"\w+=|(if|then|else|do|while|time|!|\{)$", t)]
    if words and words[0] in ("cd", "pushd", "popd"):
        to = [w for w in words[1:] if w == "-" or not w.startswith("-")]
        return [], move(cwd, "-" if words[0] == "popd" else to[0] if to else "~")
    tool = next((t for t in tools if t in ("sh", "bash", "zsh", "eval", "gh", "git")), None)
    if tool in ("sh", "bash", "zsh", "eval"):
        return [op for t in seg if " " in t for op in operations(t, cwd)], cwd
    if tool == "gh":
        rest = seg[tools.index("gh") + 1:]
        return [(cwd, "pr", rest)] if "pr" in rest and {"create", "new"} & set(rest) else [], cwd
    if tool is None:
        return [], cwd
    at = tools.index("git")
    args, folder = seg[at + 1:], cwd
    if any(t.startswith(("GIT_DIR=", "GIT_WORK_TREE=", "GIT_INDEX_FILE=")) for t in seg[:at]):
        folder = None
    while args and args[0].startswith("-"):
        opt = args.pop(0)
        if opt.startswith(("--git-dir", "--work-tree")):
            folder = None
        if opt in ("-C", "-c", "--git-dir", "--work-tree") and args:
            value = args.pop(0)
            folder = move(folder, value) if opt == "-C" else folder
    return [(folder, args[0], args[1:])] if args else [], cwd

def project(folder):
    """(top folder, branch) of a checkout of this project, or None for some other repository."""
    if folder is None:
        block("cannot tell which folder this git command runs in. Write the folder out: git -C /full/path ...")
    where = ("rev-parse", "--path-format=absolute", "--git-common-dir")
    common, top = must(folder, *where, "--show-toplevel").splitlines()
    if common != git(cwd, *where) and not git(top, "ls-tree", "HEAD", BOUNDARIES):
        return None
    return top, git(top, "branch", "--show-current")

def judge(files, folder, ref, branch, what):
    """Blocks if one of the files is not on the branch's list. The list is the committed one, so that
    an unsaved edit of boundaries.json, which the shell can also make, opens nothing."""
    units = json.loads(git(folder, "show", f"{ref}:{BOUNDARIES}") or "{}")
    bad = {f: why for f in sorted(files) if (why := outside(f, branch, units))}
    if bad:
        block(f"this {what} has files that branch '{branch}' may not change: {', '.join(list(bad)[:10])}. "
              f"Take them out with {'git restore --staged' if what == 'commit' else 'git revert'}, "
              f"in a command of its own, then retry. "
              + next(iter(bad.values())))

def named_files(folder, top, base, sub, args):
    """Files that `git add/rm/mv/commit <paths>` can bring into a commit."""
    paths = [a for a in args if not a.startswith("-")]
    literal = set()
    for p in paths:
        full = os.path.join(os.path.realpath(folder), p)
        rel = os.path.relpath(full, os.path.realpath(top))
        if os.path.isdir(full):
            literal |= {rel + "/"} if sub in ("rm", "mv") else set()
        elif sub in ("rm", "mv") or not re.search(r"^:|[*?\[]", p):
            literal.add(rel)  # also when unchanged: an earlier part of the same command may be about to write it
    if sub in ("rm", "mv"):
        return literal
    paths = paths or [":/"]
    found = names(folder, "diff", "--no-relative", "--no-renames", "--name-only", "-z", base, "--", *paths)
    found |= names(folder, "ls-files", "--full-name", "--others", "--exclude-standard", "-z", "--", *paths)
    return found | {l for l in literal if not any(f.startswith(l + "/") for f in found)}

def check_commit(folder, args, earlier):
    here = project(folder)
    if here is None:
        return
    top, on = here
    if on in PROTECTED:
        block(f"never commit or merge directly on {on}. Use a feature, fix or chore branch.")
    if any(sub in MOVES_BRANCH for _, sub, _ in earlier):
        block("run the branch switch and the commit as two commands, so the files can be checked for the right branch.")
    paths, everything, include, it = [], False, False, iter(args)
    for a in it:
        if a == "--":
            paths += it
        elif a.startswith("--"):
            everything |= a in ("--all", "--patch", "--interactive") or a.startswith("--pathspec-from-file")
            include |= a == "--include"
            if a in COMMIT_VALUES:
                next(it, None)
        elif a.startswith("-"):
            for i, c in enumerate(a[1:], 2):
                everything, include = everything or c in "ap", include or c == "i"
                if c in "mFCct" and i == len(a):
                    next(it, None)
                if c in "mFCctSu":  # the rest of the word is this option's value
                    break
        else:
            paths.append(a)
    base = "HEAD"
    if git(top, "rev-parse", "-q", "--verify", "MERGE_HEAD"):
        # Finishing a merge: compare with what git merges by itself, so only edits made by hand count.
        base = must(top, "merge-tree", "--write-tree", "HEAD", "MERGE_HEAD", ok=(0, 1)).split("\n")[0]
    changed = ("diff", "--no-relative", "--no-renames", "--name-only", "-z")
    files = names(top, *changed, "--cached", base) if include or not paths else set()
    if everything:
        files |= names(top, *changed, base)
    if paths:
        files |= named_files(folder, top, base, "commit", paths)
    for other, sub, more in earlier:
        if sub in ("add", "stage", "rm", "mv") and (project(other) or [None])[0] == top:
            files |= named_files(other, top, base, sub, more)
    judge(files, top, "HEAD", on, "commit")

def check_published(folder, name, earlier):
    """Checks what a branch changed since it left origin/qa. For a push or a new pull request."""
    here = project(folder)
    if here is None:
        return
    top, branch = here
    if any(sub in MOVES_HEAD for _, sub, _ in earlier):
        block("run the commit (or merge, switch, reset) and the push as two commands, so the new commit can be checked.")
    if re.search(r"[$`]", name):
        block("cannot tell which branch this publishes. Write the branch name out, or use HEAD.")
    ref, short = name, name.removeprefix("refs/heads/")
    for known in ("refs/heads/" + short, "refs/remotes/origin/" + short):
        if name != "HEAD" and git(top, "rev-parse", "-q", "--verify", known):
            ref, branch = known, short
            break
    # What the pull request would show ...
    files = set()
    for base in must(top, "merge-base", "--all", QA, ref).split():
        files |= names(top, "diff", "--no-relative", "--no-renames", "--name-only", "-z", base, ref)
    # ... that this branch did itself: not in commits of another branch on origin (a stacked branch), and in a
    # merge only what differs from git's automatic result.
    if files:
        files &= names(top, "log", "--remerge-diff", "--no-relative", "--no-renames", "--name-only", "-z", "--format=",
                       ref, "--not", QA, f"--exclude=origin/{branch}", "--remotes=origin")
    judge(files, top, ref, branch, "branch")

def check_push(folder, args, earlier):
    if "-d" in args or "--delete" in args:
        return
    refs = [a.lstrip("+") for a in args if not a.startswith("-")][1:] or ["HEAD"]
    for ref in refs:
        if ref == "HEAD" and (project(folder) or [None, None])[1] in PROTECTED:
            block("never push to main or qa. Open a PR into qa, and Cris merges it.")
        if not re.match(r":.", ref):  # ":name" deletes a remote branch
            name = ref.split(":")[0] or ref
            check_published(folder, "HEAD" if name == "@" else name, earlier)

def check_pr(folder, args, earlier):
    head = "HEAD"
    for a, b in zip(args, args[1:] + [""]):
        head = b if a in ("-H", "--head") else a[7:] if a.startswith("--head=") else head
    check_published(folder, head.split(":")[-1], earlier)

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
    ops = operations(inp.get("command", ""), cwd)
    for i, (folder, sub, args) in enumerate(ops):
        if sub == "merge" and (project(folder) or [None, None])[1] in PROTECTED:
            block("never commit or merge directly on main or qa. Use a feature, fix or chore branch.")
        check = {"commit": check_commit, "push": check_push, "pr": check_pr}.get(sub)
        if check:
            check(folder, args, ops[:i])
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
