#!/usr/bin/env bash
# Helper for the verify-pr skill. Reads the PR with gh, never edits code.
#   verdict.sh guard <pr>         refuse if this session wrote the PR; print head SHA, files, risk tier
#   verdict.sh stale <pr>         list VERDICT comments and say which are stale (SHA != head)
#   verdict.sh post <pr> <file>   post <file> as the verdict comment after safety checks
set -euo pipefail

cmd=${1:-}; pr=${2:-}
[[ $pr =~ ^[0-9]+$ ]] || { echo "usage: verdict.sh guard|stale|post <pr-number> [file]" >&2; exit 2; }
repo=$(gh repo view --json nameWithOwner -q .nameWithOwner)

head_sha() { gh pr view "$pr" --json headRefOid -q .headRefOid; }

# Refuse when the current checkout is the PR branch, or when this worktree's reflog
# shows it created any of the PR's commits (the reflog is per worktree).
guard_own() {
  local branch; branch=$(gh pr view "$pr" --json headRefName -q .headRefName)
  if [[ "$(git branch --show-current)" == "$branch" ]]; then
    echo "REFUSE: this checkout is on the PR branch $branch. Run verify-pr from a fresh session." >&2; exit 3
  fi
  local made; made=$(git reflog --format='%H %gs' | awk '$2 ~ /^commit/ {print $1}' | sort -u)
  for sha in $(gh pr view "$pr" --json commits -q '.commits[].oid'); do
    if grep -qx "$sha" <<<"$made"; then
      echo "REFUSE: commit $sha of PR #$pr was made in this worktree. Run verify-pr from a fresh session." >&2; exit 3
    fi
  done
}

case $cmd in
guard)
  guard_own
  files=$(gh pr diff "$pr" --name-only)
  echo "PR #$pr head $(head_sha)"
  echo "Changed files:"; sed 's/^/  /' <<<"$files"
  # Paths where a wrong change is costly: verifier runs on Sonnet and Cris is told.
  risky=$(grep -E '^(internal/(cite|checker|teach|auth|domain)|api/|migrations/|\.claude/hooks/|\.github/workflows/|cmd/api/)|prompt|secur|billing|pay' <<<"$files" || true)
  if [[ -n $risky ]]; then
    echo "Tier: SONNET (risky paths below; also escalate to Cris)"; sed 's/^/  /' <<<"$risky"
  elif [[ $(gh pr view "$pr" --json additions,deletions -q '.additions+.deletions') -le 200 ]]; then
    echo "Tier: HAIKU (docs or small diff)"
  else
    echo "Tier: SONNET (diff over 200 lines)"
  fi
  if grep -q '^web/' <<<"$files"; then echo "Web: yes (run mock e2e and open the changed screen)"; else echo "Web: no"; fi
  ;;
stale)
  head=$(head_sha)
  gh api "repos/$repo/issues/$pr/comments" --paginate \
    -q '.[] | select(.body | test("(^|\n)VERDICT: ")) | [.id, .html_url, (.body | capture("Head: (?<s>[0-9a-f]{40})").s // "none"), (.body | capture("(?<v>VERDICT: [A-Z+]+)").v)] | @tsv' |
  while IFS=$'\t' read -r id url sha first; do
    if [[ $sha == "$head" ]]; then echo "CURRENT $first $sha $url"; else echo "STALE   $first $sha (head is now $head) $url"; fi
  done
  ;;
post)
  file=${3:-}; [[ -f $file ]] || { echo "post needs a verdict file" >&2; exit 2; }
  guard_own
  head=$(head_sha)
  grep -qE '^VERDICT: (PASS|PASS\+NOTES|FAIL)$' <(head -1 "$file") || { echo "REFUSE: first line must be VERDICT: PASS, PASS+NOTES or FAIL" >&2; exit 4; }
  grep -qx "Head: $head" "$file" || { echo "REFUSE: verdict file does not name the current head $head. The PR moved: verify again." >&2; exit 4; }
  # No secrets or private data in a public-facing comment.
  if grep -nEi 'sk-[a-z0-9_-]{16,}|gh[pousr]_[a-z0-9]{20,}|github_pat_|-----BEGIN|postgres(ql)?://[^:@/ ]+:[^@/ ]+@|(api_key|token|secret|password)[[:space:]]*[=:][[:space:]]*[^[:space:]]{8,}|[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}|/Users/|/home/' "$file"; then
    echo "REFUSE: the lines above look like a secret, an email or a local path. Remove them." >&2; exit 5
  fi
  if gh api "repos/$repo/issues/$pr/comments" --paginate -q '.[].body' | grep -qx "Head: $head"; then
    echo "REFUSE: a verdict for $head is already posted. One verdict per head SHA." >&2; exit 6
  fi
  gh pr comment "$pr" --body-file "$file"
  # Mark older verdicts stale so nobody merges on them.
  gh api "repos/$repo/issues/$pr/comments" --paginate \
    -q ".[] | select(.body | startswith(\"VERDICT:\")) | select(.body | contains(\"Head: $head\") | not) | .id" |
  while read -r id; do
    body=$(gh api "repos/$repo/issues/comments/$id" -q .body)
    gh api -X PATCH "repos/$repo/issues/comments/$id" -f body="STALE (head is now $head)
$body" >/dev/null
    echo "marked comment $id stale"
  done
  ;;
*) echo "usage: verdict.sh guard|stale|post <pr-number> [file]" >&2; exit 2 ;;
esac
