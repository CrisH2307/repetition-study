# Security checklist (P3-LOAD, D53, gate G3)

Checked against the code on branch `chore/load-security` on 2026-11-16. Each line says what was checked and **pass** or **gap**. A gap is a finding for Cris; this unit fixed no code.

| # | Area | Result | What was checked |
|---|------|--------|------------------|
| 1 | Cookie flags | pass | `session` cookie is HttpOnly, SameSite=Lax, Secure unless `COOKIE_SECURE=false` (`internal/auth/http.go`). `render.yaml` sets it true. |
| 2 | Session token storage | pass | Invites and sessions are stored as SHA-256 hashes, never raw (`internal/auth/auth.go`). |
| 3 | Session length | pass | Fixed in P3-HARDEN. Sessions expire after 14 idle days (`domain.SessionIdleTTL`, `last_seen_at`); `POST /v1/auth/sign-out?all=true` ends all of a user's sessions. Tests `TestIdleSessionExpires`, `TestSignOutEverywhereAndRevoke`, `TestSignOutAllQuery`, `TestAuthStore` |
| 4 | Invite links | pass | Fixed in P3-HARDEN. `go run ./cmd/invite -revoke <link>` ends the invite and its sessions. Tests `TestRevokeByLink`, `TestSignOutEverywhereAndRevoke`, `TestAuthStore` |
| 5 | CSRF | pass | `http.CrossOriginProtection` wraps the whole API, sign-in included (`auth.Protect`); test `TestCrossOriginPostRefused`. SameSite=Lax is a second layer. |
| 6 | Isolation between users | pass | Tests `TestIsolation`, `TestIsolationV4`, `TestOtherUsersCourse`, `TestCourseLoopAndIsolation`. Unverified: no test was written for every route. |
| 7 | Secrets in git | pass | `.env` is gitignored; keys come from the environment; a search for `sk-or-`, `sk_live`, `sk_test`, `whsec_`, `AKIA`, private keys found none outside docs. |
| 8 | Request body limits | pass | Sign-in body 1 KB, other JSON 1 MiB, upload 20 MB plus form overhead, PDF must start with `%PDF-`. |
| 9 | Upload count and disk | pass | Fixed in P3-HARDEN. Per user: 20 uploads a day, 2 reading at once, total upload size from `UPLOADS_TOTAL_MB` (code default 200 MB; `render.yaml` sets 40 MB) (env `UPLOADS_PER_DAY`, `UPLOADS_READING_AT_ONCE`, `UPLOADS_TOTAL_MB`); 429 with plain words. Counts are in memory and reset on restart. Test `TestUploadGuard` |
| 10 | Poppler time limits | pass | `pdftotext` 60 s, each `pdftoppm` page 30 s, whole read 10 min, 200 page cap (`internal/course/pdf.go`). |
| 11 | Poppler load | pass | Fixed in P3-HARDEN. A global queue allows `POPPLER_CONCURRENT` (2) reads at once; the rest wait with status reading. No per-process memory limit. Covered by the semaphore in `readUpload`; unverified under real load |
| 12 | Container user | pass | Image runs as non-root `USER app`. |
| 13 | Server timeouts | pass | Header 5 s, read 15 s, write 30 s, idle 2 min (`internal/app/wire.go`). |
| 14 | Rate limits | pass | Fixed in P3-HARDEN. Token buckets in memory: sign-in per student address forwarded by Vercel (`RATE_SIGNIN_PER_MIN` 10) plus a larger cap per peer address (no client header is trusted, D54) (`RATE_SIGNIN_EDGE_PER_MIN` 120), writes per session (`RATE_WRITES_PER_MIN` 120), teach turns per session (`RATE_TURNS_PER_MIN` 30); 429 with plain words. Tests `TestRateLimitSignInAndTurns`, `TestSignInKeyedPerStudentBehindEdge`, `TestLimiterRefills` |
| 15 | Webhook signature | n/a | Moot: billing is deferred, no webhook exists. Re-check if P3-BILLING is ever built |
| 16 | Browser security headers | pass | Fixed in P3-HARDEN. Every API reply sets `X-Content-Type-Options: nosniff`, a strict CSP, `Cache-Control: no-store`, `Referrer-Policy`, and HSTS when the cookie is Secure. Test `TestHardenHeaders` |
| 17 | Student text as data | pass | Rule in `CLAUDE.md`; covered by the injection tests (D24). Not re-tested here. |
| 18 | Logs | gap (share tokens) | Share links put the token in the URL path, `GET /v1/shared/{token}` (`internal/app/v5.go`), so Vercel and Render request logs may hold it. Preview needs a sign-in, so a token alone is not enough. Invite tokens sit after `#`, so they are not in URLs (D29). A search found no code logging tokens. Fix (F10): record it here. Moving the token to a request body is a contract change for Cris. |
| 19 | Supabase Data API | gap until Cris checks | Supabase Data API: off (Cris switches it off in the dashboard). Not checkable from this repo. `docs/DEPLOY.md` "Supabase settings" has the steps. |

## Findings from the Fable review (S1 to S17)

Checked against `origin/qa` (commit fcdb6c3) on 2026-11-26. All 17 are gaps today. The unit column names the fix, from `FABLE-PLAN.md` section 6 (F1 to F9). Cris merges the fixes, not this doc.

| # | Area | Result | Closed by | File |
|---|------|--------|-----------|------|
| S1 | Course text sent to checker, three times per check | gap | F2 | `internal/checker/checker.go` |
| S2 | "Correct" needs no quote; `student_text` not compared | gap | F1 | `internal/checker/verify.go` |
| S3 | Finish can run past the 30 s write timeout (not reproduced live) | gap | F3 | `internal/app/wire.go` |
| S4 | Shared pack text trusted in prompts | gap | F1, F4, F6 | `internal/share/share.go` |
| S5 | Turn size and turns per session | pass | 30 turns per session (`maxTurns`); request body 1 MiB | `internal/app/handlers.go` |
| S6 | Finish has no own rate limit | gap | F3 | `internal/app/middleware.go` |
| S7 | Write limiter keys on raw cookie; GET not limited | gap | F3 | `internal/app/middleware.go` |
| S8 | Web HTML has no CSP or other headers | gap | F5 | `vercel.json` |
| S9 | PDF tool gets full environment; output not capped | gap | F7 | `internal/course/pdf.go` |
| S10 | Upload limits reset on restart | gap | F3 (env too) | `internal/app/middleware.go` |
| S11 | AI student fence stripping weaker than checker's | gap | F4 | `internal/teach/student.go` |
| S12 | AI student reply not checked by code | gap | F4 | `internal/teach/engine.go` |
| S13 | Share tokens in URLs (row 18) | gap | F10 (doc), Cris for the body change | `internal/app/v5.go` |
| S14 | Bad-link copy; invites never expire (by design) | gap | F8 (copy); expiry is Cris's call | `internal/store/auth.go` |
| S15 | Explanation sent twice to checker | gap | F5 | `web/src/api.ts` |
| S16 | Dead allowlist trust path in `approved()` | gap | F1 | `internal/checker/verify.go` |
| S17 | Teach sessions held in memory, never evicted | gap | `session-survives` (in flight) | `internal/teach/engine.go` |

## Load result for G3 (local, fake model)

Tool: `go run ./cmd/loadtest` (refuses any host but localhost, or one named with `-allow-host`). Details and numbers: `rpi/P3-LOAD/impl-log.md`. **The bar (p95 under 50 ms at 500 users) was not met on a laptop** where the test, the API and Postgres share 10 cores. Treat it as a first reading, not proof, until it is repeated on a staging copy.

## Open after P3-HARDEN

Gaps 3, 4, 9, 11, 14 and 16 are fixed. Gap 15 is moot. Still open: line 6 is unverified, and line 18 is a gap for share tokens (S13). Rate limit and upload counters are per process (one instance); share them if the app ever runs on more than one machine. The store test for gaps 3 and 4 needs `DATABASE_URL` and was skipped on the machine that wrote it.

## What a model change needs

Any change to a model, its prompt, or its route needs these checks, in this order:

1. **Injection suite.** Run `go run ./cmd/evalcheck --models "$CHECKER_MODEL" --student-model "$STUDENT_MODEL" --suites injection`.
2. **Leak suite.** Run the same command with `--suites leak`. A person must then read every AI student reply in `content/private/eval/gate_private.md`. Code only catches copied runs of 5 or more words.
3. **The gate, once, on the test split.** Use the full command in `docs/GATE.md`. Do not tune prompts on the test split to pass. Any checker prompt change voids the earlier gate run.

The gate costs money. Cris runs it.
