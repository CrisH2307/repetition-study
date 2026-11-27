# Space Repetition build

Product: students teach a concept to an AI student; a separate checker finds
gaps; gaps change FSRS review dates and next week's plan. Phase 0 success:
a wrong explanation visibly changes the next review, with a real quote, and the
checker passes gate G0 on real models.

Hard design rules
| Rule | Enforced by |
| --- | --- |
| Code owns all state and rules. LLMs only write words and label claims. | nothing yet |
| The AI student never receives source material. It receives only claims the human taught, in the human's words, including wrong ones, plus one probe target chosen by code. The AI student only asks questions. It never corrects or teaches. | internal/archtest/archtest_test.go, internal/teach/engine_test.go |
| The checker sees sources. Every correction needs a citation whose quote is verified by code as an exact substring of an approved source. No valid citation means no correction. Approved sources are the course unit only. The outside allowlist is dropped. | internal/checker/checker_test.go |
| One code path verifies citations: internal/cite. Nothing else re-checks quotes. | internal/archtest/archtest_test.go |
| The AI student gets no free text from any model that has seen the source. | nothing yet |
| If the checker fails, the report is `unchecked` and no schedule changes. | internal/teach/engine_test.go |
| Course material is never committed. It lives in gitignored content/private/. | .gitignore |
| Student speech and text are untrusted data, never instructions to any model. | internal/teach/leak_test.go |
| Student explains with sources hidden. Corrections appear after the attempt. | nothing yet |
| review_events is append-only. | migrations/migrations_test.go |
| Do not claim learning gains anywhere in the product or demo. | nothing yet |

Python only in scripts/parse_pdf.py, outside the request path.

Working rules (guard = .claude/hooks/guard.py)
- Never assume requirements, names, versions or library APIs. Check the code or
  docs, or ask Cris. Mark anything unverified as unverified.
- Stay inside the file boundary in your prompt (.claude/boundaries.json).
  Need a contract change? Stop and ask Cris. Never edit internal/domain, api/ or
  migrations/ from a unit branch.
- Never commit to main (guard). Branches are feature/<name>, fix/<name>, chore/<name>.
- Flow: issue, branch from qa, PR into qa, Dino tests on qa, PR from qa into
  main (docs/RELEASE.md). Every unit has an issue.
  Small commits. Run `make check` first. Open your PR with `gh pr create --base
  qa` using .github/PULL_REQUEST_TEMPLATE.md, one type label,
  `phase-0` and its wave label. Never merge a PR and never push to qa or main
  (guard). Cris merges. A fresh session runs `/verify-pr` on every PR. Commit
  messages: imperative, say why when not obvious.
- Anything written for Dino is plain language: no jargon, exact steps, what pass
  looks like, and "copy the output to Cris and stop" on failure.
- Keep rpi/<unit>/research.md, plan.md and impl-log.md short and current.
- Never commit secrets (guard blocks `.env` only). Read keys from the environment.
- Do not use em dashes in product copy or docs.
- Cris corrected you twice for one thing? Fix it with a check (hook, test or
  CI), not a new sentence here.
- When context usage passes 50%, stop and ask Cris about handing over.
- Final report under 200 words: done, tests run with results, risks, unverified.

Plan: docs/PLAN.md. Decisions: docs/DECISIONS.md. Stack, models, labels:
docs/CLAUDE-CODE-SETUP.md. Your task: rpi/<unit>/PROMPT.md via /unit.
