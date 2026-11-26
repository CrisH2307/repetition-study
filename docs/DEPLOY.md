# Deploy (P1-DEPLOY, moved to Render in D54)

Shape: Vercel serves the web app. The API runs as the Docker image from `Dockerfile` on Render's free web service. The database is free Postgres on Supabase. Vercel forwards `/v1/*` and `/healthz` to the API, so the sign-in cookie stays on one site (D45).

Nothing here costs money. Never paste secrets into git. You do every account step yourself.

## Risks, in plain words

- **Sleep.** The free API goes to sleep after 15 minutes with no visits. The first visit after that takes about a minute to wake. Tell students to expect it.
- **Slow.** It gets 0.1 of a CPU and 512 MB. Reading a PDF will be slow, and big files may fail.
- **Region.** The free service runs in the US (D17: the database was meant to be Canadian, so this is disclosed to students). Whether Render's free plan offers a Canadian region is unverified. Supabase stays the database.
- **No shell.** Free Render has no shell. Invites and exports run from your laptop (section D).
- **Files vanish.** Render wipes the disk on restart. The app keeps nothing on disk that must survive (PDF reading uses a temporary folder it deletes).
- **Sign-in limit.** Render's docs do not say which header holds a visitor's address (unverified), so the API trusts none. The "edge" sign-in cap (`RATE_SIGNIN_EDGE_PER_MIN`, 120) now counts everyone together.

## What is and is not verified

Checked in Vercel's docs (2026-11-16): a rewrite to an outside URL keeps the browser address and acts as a reverse proxy.
**Not stated in the docs, so unverified:** whether cookies (`Set-Cookie`) and POST bodies pass through, whether live streams (SSE) are streamed or buffered, any proxy time limit, and whether the catch-all rule leaves real files alone. If live streams do not work through Vercel, the study chat will look stuck. Test step E. If it fails, tell Cris.
Checked in Render's docs (2026-11-22): free plans cannot use a pre-deploy command, have no shell, and have a wiped disk; free services sleep after 15 minutes and wake in about a minute; `render.yaml` fields `runtime`, `plan`, `healthCheckPath`, `dockerfilePath` exist. **Unverified:** the `sync: false` secret syntax (read from a summary), which regions free allows, and the client address header.

## A. Cut-over order

1. Section B: create the Render service from `render.yaml`.
2. Set the secrets, then check `https://repetition-study.onrender.com/healthz` says ok.
3. Only then release qa to main. That switches Vercel to Render.
4. Test section E on the Vercel address.
5. Delete the Fly app yourself, last.

## B. API on Render (free)

1. Create a Render account yourself. Choose New, Blueprint, pick `CrisH2307/repetition-study`, branch `qa`. It reads `render.yaml`.
2. Render asks for the secrets (they are named in `render.yaml`, values never in git): `DATABASE_URL` (the Supabase address), `APP_URL` (your Vercel address), `OPENROUTER_API_KEY`, `GROQ_API_KEY` (only for a `groq/...` model), `STUDENT_MODEL`, `CHECKER_MODEL`, `MONTHLY_CAP_USD`. `COOKIE_SECURE` is already `true`.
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
