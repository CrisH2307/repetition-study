# Deploy (P1-DEPLOY, moved to Render in D54)

Shape: Vercel serves the web app. The API runs as the Docker image from `Dockerfile` on Render's free web service. The database is free Postgres on Supabase. Vercel forwards `/v1/*` and `/healthz` to the API, so the sign-in cookie stays on one site (D45).

Nothing here costs money. Never paste secrets into git. You do every account step yourself.

## Risks, in plain words

- **Sleep.** The free API goes to sleep after 15 minutes with no visits. The first visit after that takes about a minute to wake. Tell students to expect it.
- **Slow.** It gets 0.1 of a CPU and 512 MB. Reading a PDF will be slow, and big files may fail.
- **Region.** The free service runs in the US (D17: the database was meant to be Canadian, so this is disclosed to students). Whether Render's free plan offers a Canadian region is unverified. Supabase stays the database.
- **No shell.** Free Render has no shell. Invites and exports run from your laptop (section D).
- **Files vanish.** Render wipes the disk on restart. The app keeps nothing on disk that must survive (PDF reading uses a temporary folder it deletes).
- **Sign-in limit.** Render's docs do not say which header holds a visitor's address (unverified), so the API trusts none. The sign-in limit for each network address (`RATE_SIGNIN_EDGE_PER_MIN`, 120 a minute) now counts all students together.

- **Database pause.** Supabase's free plan pauses a project after 7 days with little database activity (Supabase's free-plan page). `/healthz` checks the database, and a keep-alive ping runs every 3 days. Whether that stops Supabase from pausing is unverified. If the app says it cannot reach the database, check whether Supabase paused the project and restore it there.
- **Restore window.** Supabase's docs say a paused project can be restored for 90 days or 1 year. Sources conflict (unverified). Check the dashboard.
- **Slow first wake.** Vercel waits up to 120 seconds for the API's first reply. A cold wake (about a minute) therefore makes the student wait instead of failing.
- **Backups.** Free-plan backups may not be downloadable (unverified). Keep using `deploy/backup.sh` from your laptop. Never upload dumps to GitHub, not even as build artifacts.

## What is and is not verified

Checked in Vercel's docs (2026-11-16): a rewrite to an outside URL keeps the browser address and acts as a reverse proxy.
**Not stated in the docs, so unverified:** whether cookies (`Set-Cookie`) and POST bodies pass through, whether live streams (SSE) are streamed or buffered, any proxy time limit, and whether the catch-all rule leaves real files alone. If live streams do not work through Vercel, the study chat will look stuck. Test step E. If it fails, tell Cris.
Checked in Render's docs (2026-11-22): free plans cannot use a pre-deploy command, have no shell, and have a wiped disk; free services sleep after 15 minutes and wake in about a minute; `render.yaml` fields `runtime`, `plan`, `healthCheckPath`, `dockerfilePath` exist. **Unverified:** the `sync: false` secret syntax (read from a summary), which regions free allows, and the client address header.

## Supabase settings (do this first)

Why: Supabase's Data API can show your app's tables to anyone holding the project's public key. The app connects to Postgres directly, so it does not need the Data API.

1. Open your project in the Supabase dashboard. Click **Settings**, then **Data API**.
2. Switch off the Data API. (The switch may be named "Enable Data API". Name unverified.)
3. Open **Security Advisor** from the dashboard menu (location unverified). Read every item.
4. Pass: the Data API is off and Security Advisor shows no error about exposed tables. If an error is still there, copy its wording to Cris and stop. Never paste keys into a message.

## A. Cut-over order

1. Section B: create the Render service from `render.yaml`.
2. Set the secrets, then check `https://repetition-study.onrender.com/healthz` says ok.
3. Only then release qa to main. That switches Vercel to Render.
4. Test section E on the Vercel address.
5. If an old Fly app still exists, delete it yourself, last. Cris confirms it is gone.

## B. API on Render (free)

1. Create a Render account yourself. Choose New, Blueprint, pick `CrisH2307/repetition-study`, branch `qa`. It reads `render.yaml`.
2. Render asks for the secrets (they are named in `render.yaml`, values never in git): `DATABASE_URL`, `APP_URL` (your Vercel address), `OPENROUTER_API_KEY`, `GROQ_API_KEY` (only for a `groq/...` model), `STUDENT_MODEL`, `CHECKER_MODEL`, `MONTHLY_CAP_USD`, `DB_MAX_CONNS`. `COOKIE_SECURE` is already `true`.
   - `DATABASE_URL` is the Supabase **session pooler** address: port **5432**, IPv4, ending in `?sslmode=require`. Copy it from the Connect button in Supabase (button name unverified).
   - Why not the direct address: on the free plan it is IPv6 only (Supabase docs), and Render may not reach it.
   - Why not port **6543** (transaction mode): it breaks the start-up migration lock and pgx prepared statements.
   - `DB_MAX_CONNS`: use `4`, the value already in `render.yaml`. Supabase's pooler client limit is unverified. Read it in the Supabase dashboard and keep this number below it.
3. The service name must be `repetition-study`, because `vercel.json` points at `https://repetition-study.onrender.com`. If Render gives another name, change both rewrites in `vercel.json` to match (and `cmd/loadtest/main_test.go`).
4. Tables: free Render cannot run a pre-deploy command, so the image runs `migrate` each time it starts, then the API. It is safe to repeat (it skips finished migrations and takes a lock). If it fails, the service does not start and the Render log shows why.
5. Check: `https://repetition-study.onrender.com/healthz` answers ok (the first try may take a minute).

## C. Backups and one restore test

1. Supabase backups: check on its dashboard how long the free plan keeps them and write it here: ______ (unverified).
2. Your own copy: run `deploy/backup.sh` once a day with `DATABASE_URL` set (needs `pg_dump`). Keep the file somewhere in Canada.
3. Restore test, once, before real students: use a local Postgres or an empty scratch database, then
   `RESTORE_URL=<scratch url> deploy/restore-test.sh backup-<date>.dump`.
4. Pass: no errors, and the number is not 0. On failure copy the output to Cris and stop.

## D. Invites and exports (run from your laptop)

Render's free plan has no shell, so run the commands from the repo on your laptop (Go installed), pointed at the live database. Set the two variables in that terminal first (do not save them in a file in git):

```
export DATABASE_URL="<the Supabase address>"
export APP_URL="<your Vercel address>"
```

Make an invite:

```
go run ./cmd/invite -name Dino
```

It prints one link ending in `/invite#...`. Send it **privately** (D35): the link keeps working after first use and always signs in the same person, so it works like a password. It is how a student adds a second device. Anyone who has it can sign in as them.

Pilot numbers and disputes as CSV:

```
go run ./cmd/export -metrics > metrics.csv
go run ./cmd/export -disputes > disputes.csv
```

`-metrics -weeks 4` limits history (default 12). They print nothing but CSV when it works.

## E. Final check

Sign in with the invite link, open a study chat, and watch the AI student's replies appear as they stream. If the page stays blank until the end, or sign-in does not stick, copy what you saw to Cris and stop.

## F. Vercel project

1. Vercel, Add New Project, import `CrisH2307/repetition-study`.
2. Root Directory: the repo root. Framework Preset: Other. `vercel.json` sets build, output and the API address.
3. Production branch: `main`.
4. Deploy. Open the Vercel URL. `/healthz` should say ok (the API may need a minute to wake).
5. The same build also puts the landing page from `site/` at `/welcome`. Open `<your Vercel address>/welcome`: you should see the page with its pictures. It needs no sign-in.

## G. Rollback

Use this if the live site is broken after a release. The full release steps are in `docs/RELEASE.md`.

1. **Web (Vercel):** open the project, then Deployments. Find the last deployment that worked. Promote it or redeploy it.
2. **API (Render):** open the `repetition-study` service, then Deploys. Find the last deploy that worked and redeploy it. Wait for `/healthz` to say ok.
3. **Database:** it does not roll back. Fix a bad migration with a new one, or restore a backup (`docs/RESTORE.md`). A restore over the live database is Cris's decision.
4. Check `https://repetition-study.onrender.com/healthz`, then run the smoke test in `docs/RELEASE.md`, step 11.

**Cris: confirm the exact button names** on Vercel and Render. They were not checked here.
