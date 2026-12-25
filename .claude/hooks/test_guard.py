#!/usr/bin/env python3
"""Feeds sample hook JSON to guard.py and checks block (exit 2) or allow (exit 0).
Uses throwaway git repos, never the live checkout, and never runs the commands."""
import json, os, subprocess, sys, tempfile
from concurrent.futures import ThreadPoolExecutor

GUARD = os.path.join(os.path.dirname(os.path.abspath(__file__)), "guard.py")
BOUNDS = {
    "UNIT": {"branch": "feature/unit", "allow": ["internal/x/", "rpi/UNIT/"], "deny": ["internal/x/secret/"]},
    "PFX": {"branch": "NEEDS_CRIS_REVIEW/topic*", "allow": ["docs/"]},
    "ALL": {"branch": "feature/all", "allow": ["*"]},
    "LIST": {"branch": "NEEDS_CRIS_REVIEW/file-list*", "allow": [".claude/boundaries.json"]},
}


def make_repo(branch, bounds=BOUNDS):
    d = tempfile.mkdtemp()
    subprocess.run(["git", "init", "-q", "-b", branch], cwd=d, check=True, capture_output=True)
    os.makedirs(os.path.join(d, ".claude"))
    if bounds is not None:
        with open(os.path.join(d, ".claude", "boundaries.json"), "w") as f:
            json.dump(bounds, f)
    write(d, "web/old.ts", "internal/x/old.go", "README.md")
    save(d)
    g(d, "update-ref", "refs/remotes/origin/qa", "HEAD")
    return d


def g(repo, *args, rc=(0,)):
    """Runs real git in a throwaway repo."""
    r = subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false",
                        "-c", "core.hooksPath=/dev/null", "-C", repo, *args], capture_output=True, text=True)
    assert r.returncode in rc, (args, r.stderr)
    return r.stdout.strip()


def write(repo, *paths, text="one\n"):
    for path in paths:
        full = os.path.join(repo, path)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, "w") as f:
            f.write(text)


def save(repo):
    g(repo, "add", "-A")
    g(repo, "commit", "-q", "-m", "x")


def run(repo, tool, **inp):
    p = subprocess.run([sys.executable, GUARD], capture_output=True, text=True,
                       input=json.dumps({"tool_name": tool, "tool_input": inp, "cwd": repo}))
    return p.returncode, p.stderr


fails = []


def check(name, want, got):
    if got[0] != want:
        fails.append(f"{name}: want exit {want}, got {got[0]}: {got[1].strip()}")


def bash(repo, cmd):
    return run(repo, "Bash", command=cmd)


def each(name, want, repo, cmds=None):
    """The guard only reads the repo, so the commands of one group are checked at the same time."""
    cmds = cmds or ["git push", "gh pr create"]
    with ThreadPoolExecutor(8) as pool:
        for cmd, got in zip(cmds, pool.map(lambda c: bash(repo, c), cmds)):
            check(f"{name}: {cmd}", want, got)


def edit(repo, path, tool="Edit"):
    return run(repo, tool, file_path=os.path.join(repo, path))


feat = make_repo("feature/unit")
qa = make_repo("qa")
mainr = make_repo("main")
unk = make_repo("feature/unknown")
pfx = make_repo("NEEDS_CRIS_REVIEW/topic-two")
nofile = make_repo("feature/unknown", bounds=None)
for b in ("NEEDS_CRIS_REVIEW/qa-fix", "feature/qa-tweak"):
    g(feat, "branch", b)

# Pushes that must be blocked
each("block", 2, feat, ["git push origin main", "git push origin qa", "git push origin HEAD:qa", "git push origin HEAD:main",
            "git push origin +feature/unit:refs/heads/qa", "git push -f origin qa", "git -C . push origin qa",
            "echo hi && git push origin qa", "git push --mirror", "git push --all origin",
            "git push --branches origin"])
check("bare push on qa", 2, bash(qa, "git push"))
check("push HEAD on main", 2, bash(mainr, "git push origin HEAD"))
# Pushes that must be allowed
each("allow", 0, feat, ["git push -u origin feature/unit", "git push origin HEAD", "git push origin NEEDS_CRIS_REVIEW/qa-fix",
            "git push origin feature/qa-tweak", "git push"])
# Merge endpoints and older blocks
each("block", 2, qa, ["gh api -X PUT repos/o/r/pulls/5/merge", "gh api repos/o/r/merges -f base=qa", "gh pr merge 5",
            "git merge x", "git commit -m x"])
check("allow gh api read", 0, bash(feat, "gh api repos/o/r/pulls/5"))
check("block git add .env", 2, bash(feat, "git add .env"))

# Edits
check("listed unit, inside", 0, edit(feat, "internal/x/a.go"))
check("listed unit, outside", 2, edit(feat, "internal/y/a.go"))
check("listed unit, denied", 2, edit(feat, "internal/x/secret/k.go"))
check("unknown branch, outside rpi", 2, edit(unk, "internal/x/a.go"))
check("unknown branch, rpi ok", 0, edit(unk, "rpi/FOO/plan.md"))
check("unknown branch, Write", 2, edit(unk, "main.go", "Write"))
check("unknown branch, notebook", 2, run(unk, "NotebookEdit", notebook_path=os.path.join(unk, "a.ipynb")))
check("no boundaries file, outside rpi", 2, edit(nofile, "main.go"))
check("no boundaries file, rpi ok", 0, edit(nofile, "rpi/FOO/a.md"))
check("prefix entry, allowed file", 0, edit(pfx, "docs/a.md"))
check("prefix entry, other file", 2, edit(pfx, "web/a.ts"))
check("path escape blocked", 2, edit(feat, "internal/x/../y/a.go"))
bad = make_repo("feature/unit", bounds=None)
open(os.path.join(bad, ".claude", "boundaries.json"), "w").write("{oops")
check("broken json blocks", 2, edit(bad, "internal/x/a.go"))
if ".claude/boundaries.json" not in edit(unk, "internal/x/a.go")[1]:
    fails.append("error must name .claude/boundaries.json")

# Files changed through the shell are checked when they are committed (issue #270)
OUT, IN = "web/old.ts", "internal/x/old.go"


def dirty(*paths, branch="feature/unit", stage=False):
    r = make_repo(branch)
    write(r, *paths, text="two\n")
    if stage:
        g(r, "add", "-A")
    return r


r = dirty(OUT, stage=True)
check("commit: staged outside file", 2, bash(r, "git commit -m x"))
check("commit: outside file named in the error", 2, bash(r, "git commit -m x"))
if OUT not in bash(r, "git commit -m x")[1]:
    fails.append("commit error must name the file")
write(r, IN, text="two\n")
check("commit: only the named inside path goes in", 0, bash(r, f"git commit -m x {IN}"))
check("commit: rtk and env prefix", 2, bash(r, "FOO=1 rtk git commit -m x"))
check("commit: message that names a shell", 2, bash(r, "git commit -m bash"))
check("commit: inside bash -c", 2, bash(r, "bash -c 'git commit -m x'"))
check("commit: other git commands still pass", 0, bash(r, "git status && git log --grep commit"))

r = dirty(OUT)
each("commit, not staged yet", 2, r, ["git commit -a -m x", "git commit -am x", "git commit --all -m x", f"git commit -m x {OUT}",
            f"git commit -m x -- {OUT}", f"git commit {OUT} -m 'a; b'", f"git add {OUT} && git commit -m x",
            "git add -A && git commit -m x", "git add . && git commit -m x", "git add -u; git commit -m x",
            f"git add {OUT}\ngit commit -m x", "git add web && git commit -m x", "cd web && git add . && git commit -m x",
            "git add 'web/*.ts' && git commit -m x", "(cd web && git add old.ts) && git commit -m x",
            "git stage web/ && git commit -m x > /dev/null 2>&1"])
check("commit: outside file left alone", 0, bash(r, "git commit -m x"))
check("commit: add inside only", 0, bash(r, f"git add internal && git commit -m x"))

# The file is only written by the same command, so git cannot see it yet
r = make_repo("feature/unit")
each("commit, written in the same command", 2, r, [f"sed -i '' s/a/b/ {OUT} && git add {OUT} && git commit -m x",
            "cat > web/new.ts <<'EOF'\nit's new\nEOF\ngit add web/new.ts && git commit -m x",
            f"git rm {OUT} && git commit -m x", "git rm -r web && git commit -m x",
            f"git mv {IN} web/moved.go && git commit -m x", f"git mv {OUT} internal/x/ && git commit -m x"])
check("mv inside the list", 0, bash(r, f"git mv {IN} internal/x/new.go && git commit -m x"))
check("rm inside the list", 0, bash(r, f"git rm {IN} && git commit -m x"))

# Untracked, deleted and renamed files
r = dirty("web/brand-new.ts")
check("commit: new outside file with add -A", 2, bash(r, "git add -A && git commit -m x"))
check("commit: new outside file is not part of -a", 0, bash(r, "git commit -am x"))
r = make_repo("feature/unit")
os.remove(os.path.join(r, OUT))
check("commit: deleted outside file", 2, bash(r, "git commit -am x"))
r = make_repo("feature/unit")
g(r, "mv", OUT, "internal/x/moved.ts")
check("commit: renamed from outside", 2, bash(r, "git commit -m x"))
r = make_repo("feature/unit")
g(r, "mv", IN, "web/moved.go")
check("commit: renamed to outside", 2, bash(r, "git commit -m x"))

# Commits that must pass
r = dirty(IN, "internal/x/n\u00e9w file.go", "rpi/UNIT/plan.md")
MSG = "git commit -m \"$(cat <<'EOF'\nSay \"hello there\"; it's fine & (ok) > web/x\n\nEOF\n)\""
each("commit inside", 0, r, ["git add -A && git commit -m x", "git commit -am x", f"git commit -m x {IN}", "git commit -m 'a b; c && d' 2>&1 | tail -3",
            "git add internal/x/*.go && " + MSG, "git add -A && \\\n  git commit \\\n  -m x", "# don't stop\ngit commit -m x",
            "git commit -m x --author 'A B <a@example.com>' --date now", "git commit -qm 'web/old.ts'", "git commit --amend --no-edit"])
g(r, "add", "-A")
check("commit inside, staged", 0, bash(r, MSG))
check("commit: denied folder", 2, bash(dirty("internal/x/secret/k.go"), "git add -A && git commit -m x"))
check("commit: prefix entry inside", 0, bash(dirty("docs/a.md", branch="NEEDS_CRIS_REVIEW/topic-two", stage=True), "git commit -m x"))
check("commit: prefix entry outside", 2, bash(dirty(OUT, branch="NEEDS_CRIS_REVIEW/topic-two", stage=True), "git commit -m x"))
check("commit: allow everything", 0, bash(dirty(OUT, "main.go", branch="feature/all", stage=True), "git commit -m x"))
check("commit: no entry, rpi", 0, bash(dirty("rpi/A/plan.md", branch="feature/unknown", stage=True), "git commit -m x"))
check("commit: no entry, other file", 2, bash(dirty(OUT, branch="feature/unknown", stage=True), "git commit -m x"))

# The list is the committed one, so an unsaved edit of boundaries.json opens nothing
r = dirty(OUT, stage=True)
with open(os.path.join(r, ".claude", "boundaries.json"), "w") as f:
    json.dump({"UNIT": {"branch": "feature/unit", "allow": ["*"]}}, f)
check("commit: unsaved boundaries edit does not count", 2, bash(r, "git commit -m x"))
check("commit: boundaries.json itself", 2, bash(r, "git commit -m x .claude/boundaries.json"))

# The right folder: other worktrees, other repositories
r = make_repo("feature/all")
wt = os.path.join(tempfile.mkdtemp(), "wt")
g(r, "worktree", "add", "-q", "-b", "feature/unit", wt)
write(wt, OUT, text="two\n")
g(wt, "add", "-A")
each("other worktree", 2, r, [f"git -C {wt} commit -m x", f"cd {wt} && git commit -m x", f"cd {wt}/web; git commit -m x",
            f"(cd {r}); cd {wt} && git commit -m x"])
check("subshell cd does not leak", 0, bash(r, f"(cd {wt} && git status); git commit -m x"))
check("back to the wide branch", 0, bash(wt, f"git -C {r} commit -m x"))
g(r, "worktree", "add", "-q", "-b", "qa", wt + "qa")
each("qa in another worktree", 2, r, [f"git -C {wt}qa {c}" for c in ("commit -m x", "merge feature/unit", "push", "push origin HEAD")])
other = tempfile.mkdtemp()
g(other, "init", "-q", "-b", "main")
check("another project is not ours", 0, bash(r, f"cd {other} && git add -A && git commit -m x"))
each("cannot be checked, so blocked", 2, r, ["cd \"$SOMEWHERE_UNSET\" && git push", "cd /no/such/folder && git push",
            f"git --git-dir={wt}/.git push", f"GIT_DIR={wt}/.git git push", f"bash -c 'cd {wt} && git push'",
            "git switch feature/unit && git commit -m x"])

# Pushes and pull requests look at everything the branch changed since origin/qa
PUSHES = ["git push", "git push -u origin HEAD", "git push origin feature/unit", "git push origin HEAD:refs/heads/backup",
          "gh pr create --base qa --title x", "gh pr create -H feature/unit", "git push 2>&1 | tail -2 && gh pr create"]



r = dirty(IN)
save(r)
each("push inside", 0, r, PUSHES)
write(r, OUT, text="two\n")
save(r)
each("push outside", 2, r, PUSHES)
g(r, "update-ref", "refs/remotes/origin/feature/unit", "HEAD")
each("push outside, already on origin", 2, r)
g(r, "branch", "feature/all")
each("another local branch uses its own list", 0, r, ["git push origin feature/all"])
each("deleting a remote branch", 0, r, ["git push origin --delete old", "git push origin :old"])
write(r, OUT)
save(r)
each("outside file put back", 0, r)

r = make_repo("feature/unit")
g(r, "mv", OUT, "internal/x/moved.ts")
save(r)
each("push, renamed from outside", 2, r)
r = make_repo("feature/unit")
each("push of commits that do not exist yet", 2, r, ["git add -A && git commit -m x && git push", "git merge origin/qa && git push", "git switch feature/unit && gh pr create"])
check("push after harmless commands", 0, bash(r, "git fetch origin && git status && git push"))
each("push of a name that cannot be read", 2, r, ["git push origin nope", "git push origin $(cat name)",
     'git push origin "$BRANCH"'])
g(r, "update-ref", "-d", "refs/remotes/origin/qa")
each("no origin/qa to compare with", 2, r)

# Merging the latest origin/qa into the branch
MANY = "".join(f"line {i}\n" for i in range(20))


def move_qa(repo, path, text):
    """Someone else's change lands on origin/qa."""
    here = g(repo, "branch", "--show-current")
    g(repo, "switch", "-q", "--detach", "origin/qa")
    write(repo, path, text=text)
    save(repo)
    g(repo, "update-ref", "refs/remotes/origin/qa", "HEAD")
    g(repo, "switch", "-q", here)


r = dirty(IN)
save(r)
move_qa(r, OUT, "from qa\n")
each("behind qa", 0, r)
check("merge itself", 0, bash(r, "git fetch origin && git merge origin/qa"))
g(r, "merge", "-q", "--no-commit", "--no-ff", "origin/qa")
check("commit of a qa merge", 0, bash(r, "git commit --no-edit"))
check("commit of a qa merge with add -A", 0, bash(r, "git add -A && git commit --no-edit"))
write(r, "README.md", text="slipped in\n")
check("commit of a qa merge plus an outside file", 2, bash(r, "git add -A && git commit --no-edit"))
write(r, "README.md")
save(r)
each("push after merging qa", 0, r)
g(r, "reset", "-q", "--hard", "HEAD~1")
g(r, "merge", "-q", "--no-commit", "--no-ff", "origin/qa")
write(r, "README.md", text="slipped in\n")
save(r)
each("push, outside file hidden in the merge", 2, r)

# A branch stacked on another open pull request
r = make_repo("NEEDS_CRIS_REVIEW/web")
write(r, "README.md", text=MANY)
write(r, OUT, text="below\n")
save(r)
g(r, "switch", "-q", "-c", "feature/unit")
write(r, IN, text="mine\n")
save(r)
each("stacked on a branch that is not on origin", 2, r)
g(r, "update-ref", "refs/remotes/origin/NEEDS_CRIS_REVIEW/web", "NEEDS_CRIS_REVIEW/web")
each("stacked on an open pull request", 0, r)
move_qa(r, "docs/other.md", "from qa\n")
g(r, "merge", "-q", "--no-commit", "origin/qa")
check("stacked: commit of a qa merge", 0, bash(r, "git commit --no-edit"))
save(r)
each("stacked, after merging qa", 0, r)
write(r, OUT, text="mine too\n")
save(r)
each("stacked, own outside change", 2, r)

# Both the branch below and qa changed one file: git merges it alone, nobody edited it here
r = make_repo("feature/all")
write(r, "README.md", text=MANY)
save(r)
g(r, "update-ref", "refs/remotes/origin/qa", "HEAD")
write(r, "README.md", text=MANY.replace("line 1\n", "below\n"))
save(r)
g(r, "update-ref", "refs/remotes/origin/feature/all", "HEAD")
g(r, "switch", "-q", "-c", "feature/unit")
move_qa(r, "README.md", MANY.replace("line 18\n", "qa\n"))
g(r, "merge", "-q", "--no-commit", "--no-ff", "origin/qa")
check("stacked: automatic merge of one file, commit", 0, bash(r, "git commit --no-edit"))
save(r)
each("stacked: automatic merge of one file", 0, r)

# Findings of the first review of this check
r = dirty(OUT)
each("comments with apostrophes hide nothing", 2, r, [
    "# Don't add junk\ngit add -A\ngit commit -m x\n# That's all",
    "git add -A # don't forget\ngit commit -m x # we're done",
    "# it's fine\ngit commit -am \"it's\"\n# isn't it"])
each("harmless commands", 0, r, [
    "# look at the last git commit message\nls", "echo 'then git push' && ls", "git checkout -- README.md && git commit -m x",
    "cd web && ls && cd - && git commit -m x", "pushd web; popd; git commit -m x", "git add -u internal && git commit -m x",
    'cd "$(git rev-parse --show-toplevel)" && git commit -m x', "for f in rpi/*; do git add \"$f\"; done; git commit -m x",
    "cat > rpi/notes.md <<'EOF'\ngit commit -m x\ngit push\nEOF"])
new_dir = tempfile.mkdtemp()
each("a new repository somewhere else", 0, r, [
    f"cd {new_dir} && git init && git add -A && git commit -m x", f"cd {new_dir}/a && git init -q; git commit -m x",
    "cd $(mktemp -d) && git init && git add web/a && git commit -m x", 'D=$(mktemp -d); cd "$D" && git init && git commit -m x'])
check("push of the current branch by name", 0, bash(make_repo("feature/unit"), 'git push -u origin "$(git branch --show-current)"'))
# The commit check is an early warning. What it cannot see is caught when it is pushed ("push outside" above).
each("left to the push check", 0, make_repo("feature/unit"), [
    f"sed -i '' s/a/b/ {OUT} && git add -A && git commit -m x", "git add $FILES && git commit -m x",
    "cd \"$SOMEWHERE_UNSET\" && git commit -m x", "cd /no/such/folder && git commit -m x"])
r = dirty("web/new.ts")
check("add -u leaves an untracked file alone", 0, bash(r, "git add -u && git commit -m x"))
r = dirty(OUT)
save(r)
each("push seen next to comments and quotes", 2, r, [
    "# Don't wait\ngit push\n# It's up", "git push # it's up", "echo \"see #3\" && git push", "bash -c 'git push'", "x=$(git push 2>&1)",
    "echo `git push`", "echo \"$(git push)\"", "sudo -u git git push", 'gh pr create --label "git fix"', "bash <<EOF\ngit push\nEOF", "timeout 60 git push", "git -c a.b='c d' push", "git log -1 --format='%s (it)' ; git push", "ls | xargs git push",
    "git \\\n  push", "echo hi <<< EOF\ngit push", "cd /no/such/folder; git push", 'cd "$NOWHERE_UNSET"; git push'])

# Two pushed branches, one on top of the other, each judged on its own files
r = dirty(OUT)
save(r)
g(r, "update-ref", "refs/remotes/origin/feature/unit", "HEAD")
g(r, "switch", "-q", "-c", "feature/unknown")
each("new branch with the same commits (a rename)", 2, r)
write(r, "rpi/a.md")
save(r)
g(r, "update-ref", "refs/remotes/origin/feature/unknown", "HEAD")
each("branch above passes for the files of the one below", 0, r)
g(r, "switch", "-q", "feature/unit")
each("branch below is still judged when the one above is on origin", 2, r)
write(r, "internal/x/more.go")
save(r)
each("branch below, after both moved on", 2, r)
g(r, "update-ref", "refs/remotes/origin/feature/unit", "HEAD")
g(r, "switch", "-q", "feature/unknown")
each("branch above is stopped when the one below moved on", 2, r)
g(r, "merge", "-q", "-m", "x", "origin/feature/unit")
each("until it merges the one below", 0, r)

# Only the list in origin/qa counts: a branch cannot widen itself, not even with a commit
LIST = ".claude/boundaries.json"


def widen(repo, branch):
    """The branch commits an entry that allows it everything."""
    write(repo, LIST, text=json.dumps({"ME": {"branch": branch, "allow": ["*"]}, **BOUNDS}))
    save(repo)


for b in ("feature/unit", "feature/unknown", "NEEDS_CRIS_REVIEW/file-list-new"):
    r = make_repo(b)
    widen(r, b)
    each(f"{b}: only its own list changed", 0 if "file-list" in b else 2, r)
    write(r, OUT, text="two\n")
    each(f"{b}: commit after widening itself", 2, r, ["git commit -am x", f"git add {OUT} && git commit -m x"])
    fresh = make_repo(b)
    write(fresh, LIST, text="{}")
    check(f"{b}: commit the list", 0 if "file-list" in b else 2, bash(fresh, f"git commit -m x {LIST}"))
    save(r)
    each(f"{b}: push after widening itself", 2, r)
r = make_repo("feature/late")
write(r, OUT, text="two\n")
save(r)
each("before its entry is in qa", 2, r)
move_qa(r, LIST, json.dumps({"LATE": {"branch": "feature/late", "allow": ["web/"]}, **BOUNDS}))
each("entry merged into qa, branch not updated", 0, r)
write(r, OUT, text="three\n")
check("commit, entry merged into qa", 0, bash(r, "git commit -am x"))
g(r, "update-ref", "refs/remotes/origin/qa", g(r, "commit-tree", "-m", "x", g(r, "hash-object", "-w", "-t", "tree", "/dev/null")))
each("no list in origin/qa", 2, r, ["git push", "gh pr create", "git commit -am x"])
g(r, "update-ref", "-d", "refs/remotes/origin/qa")
each("no origin/qa", 2, r, ["git push", "gh pr create", "git commit -am x"])
r = make_repo("feature/unit")
g(r, "rm", "-q", LIST)
g(r, "commit", "-q", "-m", "x")
each("another clone that deleted the list", 2, feat, [f"git -C {r} push"])

# An entry without a branch name must not lock the edit that repairs it
r = make_repo("feature/unit", bounds={"OLD": {"allow": ["web/"]}, **BOUNDS})
check("entry without a branch", 0, edit(r, IN))
check("entry without a branch gives nothing", 2, edit(r, OUT))
r = dirty(OUT, stage=True)
g(r, "switch", "-q", "--detach")
if "no branch" not in bash(r, "git commit -m x")[1]:
    fails.append("detached HEAD must be named in the error")

# Errors block, they never let a command through
p = subprocess.run([sys.executable, GUARD], capture_output=True, text=True, input="not json")
check("broken hook input", 2, (p.returncode, p.stderr))
p = subprocess.run([sys.executable, GUARD], capture_output=True, text=True, env={"PATH": "/nonexistent"},
                   input=json.dumps({"tool_name": "Bash", "tool_input": {"command": "git push"}, "cwd": feat}))
check("git missing", 2, (p.returncode, p.stderr))

if fails:
    print("\n".join("FAIL " + f for f in fails))
    sys.exit(1)
print("all guard tests passed")
