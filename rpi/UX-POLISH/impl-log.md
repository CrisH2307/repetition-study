# UX-POLISH impl log

- 2026-11-26: audited on the mock API at 375 and 1100 px (research.md). Contrast already AA.
- Done all six plan steps. Kept the exact text "Next review:" because e2e and Dino's steps use it.
- Phone top bar wraps only below about 340 px, so the 320 px no-sideways-scroll test still passes.
- Screenshots: `web/e2e/shots.ts` (not a test) writes `shots/before-*` and `shots/after-*`.
- Checks: `npm test` 11 pass, `npm run build` ok, mock Playwright 19 pass. `loop.e2e.ts` (real Go API) not run.
- Unverified: real wake-up timing on the Render host behind the Vercel rewrite.
- Teammate note: wait window raised to 120 s (Vercel holds 120 s). First `sendTurn` on a 502-504 or no answer waits on `/healthz` and resends once; the question box says the server is waking.
