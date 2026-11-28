#!/usr/bin/env python3
"""Blocks actions the project rules forbid. Exit code 2 stops the tool call."""
import json, os, re, shlex, subprocess, sys

PROTECTED = ("main", "qa")

def block(reason):
    print(f"Blocked by project rules: {reason}", file=sys.stderr)
    sys.exit(2)

def git(cwd, *args):
    r = subprocess.run(["git", "-C", cwd, *args], capture_output=True, text=True)
    return r.stdout.strip()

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
    if any(a in ("--mirror", "--all") for a in args):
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
    # exact branch match wins; otherwise the longest entry whose branch ends in "*" and is a prefix of ours
    exact = [u for u, v in units.items() if v["branch"] == branch]
    pre = sorted((u for u, v in units.items() if v["branch"].endswith("*") and branch.startswith(v["branch"][:-1])),
                 key=lambda u: -len(units[u]["branch"]))
    unit = (exact + pre or [None])[0]
    if unit is None:
        if not rel.startswith("rpi/"):
            block(f"branch '{branch}' has no entry in .claude/boundaries.json, so only rpi/ is editable. "
                  f"Add an entry for it to .claude/boundaries.json (ask Cris), then retry. Tried: {rel}")
        sys.exit(0)
    rule = units[unit]
    match = lambda p: p == "*" or rel == p or (p.endswith("/") and rel.startswith(p))
    if any(match(p) for p in rule.get("deny", [])) or not any(match(p) for p in rule["allow"]):
        block(f"{rel} is outside {unit}'s files: {rule['allow']}. Stop and ask Cris if the contract must change.")
sys.exit(0)
