#!/usr/bin/env bash
# Read-only release check for a qa -> main release. See docs/RELEASE.md.
# Prints: the PRs waiting, each PR's latest verdict, CI on the qa head, risky files.
# Writes nothing: no fetch, no push, no merge, no comments. Run `git fetch origin` first.
# Exit 0 = nothing blocks the release. Exit 1 = something needs a human. Exit 2 = could not run.
# Verdict comments come from the verify-pr skill: first line "VERDICT: PASS|PASS+NOTES|FAIL"
# and a line "Head: <40 hex sha>".
set -uo pipefail

MAIN=${MAIN_REF:-origin/main}
QA=${QA_REF:-origin/qa}
# Paths from step 6 of the checklist. A match means: run a blast-radius check.
RISKY='^(migrations/|vercel\.json$|render\.yaml$|Dockerfile|internal/(auth|checker|cite)/)'

for ref in "$MAIN" "$QA"; do
  git rev-parse --verify -q "$ref^{commit}" >/dev/null || { echo "Cannot find $ref. Run: git fetch origin" >&2; exit 2; }
done
repo=$(gh repo view --json nameWithOwner -q .nameWithOwner 2>/dev/null) || { echo "gh is not signed in or not in a repo" >&2; exit 2; }
qa_sha=$(git rev-parse "$QA")
problems=0
bad() { echo "  PROBLEM: $*"; problems=$((problems + 1)); }

echo "== Release check: $MAIN..$QA"
echo "qa commit (freeze this one): $qa_sha"
echo "local copy of qa last fetched: $(stat -f %Sm -t '%Y-%m-%d %H:%M' "$(git rev-parse --git-path FETCH_HEAD)" 2>/dev/null || echo unknown)"

# Step 2: PRs waiting. Merge commits look like "Merge pull request #12 from ...".
prs=$(git log --merges --format=%s "$MAIN..$QA" | sed -n 's/^Merge pull request #\([0-9][0-9]*\).*/\1/p' | sort -n -u)
count=$(printf '%s\n' "$prs" | grep -c .)
echo
echo "== Step 2: $count PRs waiting"

# Step 3: size.
stat=$(git diff --shortstat "$MAIN...$QA")
changed=$(git diff --numstat "$MAIN...$QA" | awk '{s+=$1+$2} END {print s+0}')
echo "Size: ${stat:-no changes} (lines changed: $changed)"
if [ "$count" -gt 10 ] || [ "$changed" -gt 1500 ]; then
  bad "big release (over 10 PRs or 1500 lines). Consider releasing in two steps."
fi
[ "$count" -eq 0 ] && { echo "Nothing to release."; exit 0; }

# Step 4: verdicts.
echo
echo "== Step 4: verdict per PR"
for n in $prs; do
  title=$(gh pr view "$n" --json title -q .title 2>/dev/null | cut -c1-60)
  head=$(gh pr view "$n" --json headRefOid -q .headRefOid 2>/dev/null)
  # Latest comment that starts with a VERDICT line (old ones are re-labelled STALE by the skill).
  line=$(gh api "repos/$repo/issues/$n/comments" --paginate -q \
    '.[] | select(.body | test("^VERDICT: (PASS|PASS\\+NOTES|FAIL)")) | [(.body | capture("^VERDICT: (?<v>[A-Z+]+)").v), (.body | capture("Head: (?<s>[0-9a-f]{40})").s // "none")] | @tsv' 2>/dev/null | tail -1)
  if [ -z "$line" ]; then
    printf '  #%-4s NO VERDICT  %s\n' "$n" "$title"; bad "PR #$n has no verdict. Verify it or hold the release."; continue
  fi
  verdict=${line%%$'\t'*}; vsha=${line##*$'\t'}
  if [ "$verdict" = FAIL ]; then
    printf '  #%-4s FAIL        %s\n' "$n" "$title"; bad "PR #$n has a FAIL verdict."; continue
  fi
  if [ "$vsha" = none ] || ! git merge-base --is-ancestor "$vsha" "$QA" 2>/dev/null; then
    printf '  #%-4s %-11s verdict commit is not in qa  %s\n' "$n" "$verdict" "$title"; bad "PR #$n verdict names a commit that is not in qa."; continue
  fi
  if [ -n "$head" ] && [ "$vsha" != "$head" ]; then
    printf '  #%-4s %-11s STALE (PR moved after the verdict)  %s\n' "$n" "$verdict" "$title"; bad "PR #$n changed after its verdict. Verify again."; continue
  fi
  printf '  #%-4s %-11s ok  %s\n' "$n" "$verdict" "$title"
done

# Step 5: CI on the qa head.
echo
echo "== Step 5: CI on qa head ${qa_sha:0:10}"
runs=$(gh api "repos/$repo/commits/$qa_sha/check-runs" --paginate -q '.check_runs[] | [.name, .status, (.conclusion // "-")] | @tsv' 2>/dev/null)
if [ -z "$runs" ]; then
  bad "no CI runs found for the qa head."
else
  printf '%s\n' "$runs" | awk -F'\t' '{printf "  %-30s %s %s\n", $1, $2, $3}'
  printf '%s\n' "$runs" | awk -F'\t' '$2!="completed" || ($3!="success" && $3!="skipped" && $3!="neutral") {bad=1} END {exit bad}' || bad "CI is not all green on the qa head."
fi

# Step 6: risky files.
echo
echo "== Step 6: risky files in the range"
risky=$(git diff --name-only "$MAIN...$QA" | grep -E "$RISKY" || true)
if [ -z "$risky" ]; then echo "  none"; else
  printf '%s\n' "$risky" | sed 's/^/  /'
  echo "  -> run a blast-radius check on these and paste the proof in the release PR."
  printf '%s\n' "$risky" | grep -q '^migrations/' && echo "  -> migration present: step 7 (backup, safe with the old API running)."
  printf '%s\n' "$risky" | grep -qE '^internal/(checker)/' && echo "  -> checker changed: step 8 (gate G0 re-run needed)."
fi

echo
if [ "$problems" -eq 0 ]; then echo "RESULT: nothing blocks. Steps 1, 7 to 13 still need a person."; exit 0; fi
echo "RESULT: $problems problem(s). Do not release yet."
exit 1
