# Release checklist (qa to main)

A release moves everything waiting on `qa` to `main`. `main` is what students see: the web app on Vercel and the API on Render both build from `main`. Do the steps in order. At the first "no", stop and tell Cris.

Start with this command. It only reads and changes nothing:

```bash
git fetch origin
scripts/release_check.sh
```

It lists the waiting PRs, the verdict on each one, whether the checks are green on the qa head, and which risky files changed. It exits with a failure (the word PROBLEM appears) when something needs a person. Passing it does not finish the release. Steps 1, 7 to 13 are still yours.

## Before the release PR

1. **Freeze.** Write down the qa commit number the script prints. Nobody merges into qa until the release is done. If someone does, start again at step 1.
2. **List what ships.** Put every PR the script lists in the release PR, one plain line each.
3. **Size check.** More than about 10 PRs or 1,500 changed lines? Ask Cris if the release can be split in two. Small releases are easier to undo.
4. **Every PR has a verdict.** Each PR needs a PASS or PASS+NOTES comment from a session that did not write it. The script shows "NO VERDICT" or "STALE" when that is missing or out of date. No verdict means verify it now, or leave that PR out.
5. **Checks are green on the frozen qa commit.** The script prints go, e2e and build. They must be success, on this commit and not an older one.
6. **Risky files.** The script lists risky files: `migrations/`, `vercel.json`, `render.yaml`, `Dockerfile`, `internal/auth/`, `internal/checker/`, `internal/cite/`. If any show up, ask for a blast-radius check on them and paste the proof in the release PR.
7. **Database changes.** Is there a new file in `migrations/`? It must work while the old API is still running, because the API and the web do not deploy at the same moment. Take a backup first (see `docs/RESTORE.md`).
8. **Checker or student prompt changed?** Then gate G0 must have been run again on the chosen model after that change. If not, stop.
9. **Dino tests the frozen qa commit** with `docs/TESTING.md` and says pass. Any new merge into qa means going back to step 1.

## Release day

10. **Deploy order: API first.** On Render, deploy the frozen commit by hand and wait until `/healthz` says ok. Then Cris merges the release PR (merge commit, not squash). That ships the web on Vercel.
11. **Smoke test the live site** (5 minutes): sign in, teach one turn, finish, see the report and a changed review date. If any of it fails, go to step 12.
12. **Rollback is written down before you merge.** See the section below. Know which button you would press before you press merge.
13. **After.** Tag `main` as `release-YYYY-MM-DD`. Tell people qa is open again.

## Rollback

Do this if the live site is broken after the merge.

- **Web (Vercel):** open the project, then Deployments. Find the last deployment that worked and promote it or redeploy it.
- **API (Render):** open the `repetition-study` service, then Deploys. Find the last deploy that worked and redeploy it.
- **Cris: confirm the exact button names.** The steps above are general; the dashboard labels were not checked.
- **Database:** only goes forward. A bad migration is fixed with a new migration, or by restoring the backup from step 7 (`docs/RESTORE.md`). A restore over the live database is Cris's decision.
- The full steps are also in `docs/DEPLOY.md`, section G.
- After a rollback, check `/healthz` and repeat the smoke test in step 11.
