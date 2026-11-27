#!/usr/bin/env python3
"""Feeds sample hook JSON to guard.py and checks block (exit 2) or allow (exit 0).
Uses throwaway git repos, never the live checkout, and never runs the commands."""
import json, os, subprocess, sys, tempfile

GUARD = os.path.join(os.path.dirname(os.path.abspath(__file__)), "guard.py")
BOUNDS = {
    "UNIT": {"branch": "feature/unit", "allow": ["internal/x/", "rpi/UNIT/"], "deny": ["internal/x/secret/"]},
    "PFX": {"branch": "NEEDS_CRIS_REVIEW/topic*", "allow": ["docs/"]},
}


def make_repo(branch, bounds=BOUNDS):
    d = tempfile.mkdtemp()
    subprocess.run(["git", "init", "-q", "-b", branch], cwd=d, check=True, capture_output=True)
    os.makedirs(os.path.join(d, ".claude"))
    if bounds is not None:
        json.dump(bounds, open(os.path.join(d, ".claude", "boundaries.json"), "w"))
    return d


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


def edit(repo, path, tool="Edit"):
    return run(repo, tool, file_path=os.path.join(repo, path))


feat = make_repo("feature/unit")
qa = make_repo("qa")
mainr = make_repo("main")
unk = make_repo("feature/unknown")
pfx = make_repo("NEEDS_CRIS_REVIEW/topic-two")
nofile = make_repo("feature/unknown", bounds=None)

# Pushes that must be blocked
for cmd in ["git push origin main", "git push origin qa", "git push origin HEAD:qa", "git push origin HEAD:main",
            "git push origin +feature/unit:refs/heads/qa", "git push -f origin qa", "git -C . push origin qa",
            "echo hi && git push origin qa", "git push --mirror", "git push --all origin"]:
    check("block " + cmd, 2, bash(feat, cmd))
check("bare push on qa", 2, bash(qa, "git push"))
check("push HEAD on main", 2, bash(mainr, "git push origin HEAD"))
# Pushes that must be allowed
for cmd in ["git push -u origin feature/unit", "git push origin HEAD", "git push origin NEEDS_CRIS_REVIEW/qa-fix",
            "git push origin feature/qa-tweak", "git push"]:
    check("allow " + cmd, 0, bash(feat, cmd))
# Merge endpoints and older blocks
for cmd in ["gh api -X PUT repos/o/r/pulls/5/merge", "gh api repos/o/r/merges -f base=qa", "gh pr merge 5",
            "git merge x", "git commit -m x"]:
    check("block " + cmd, 2, bash(qa, cmd))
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

if fails:
    print("\n".join("FAIL " + f for f in fails))
    sys.exit(1)
print("all guard tests passed")
