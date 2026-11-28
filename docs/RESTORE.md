# Restore drill (P3-LOAD, D53)

Do this once before real students, then every month. It proves a backup can really be loaded. It never touches the live database.

Needs: `pg_dump`, `pg_restore` and `psql` on your laptop. Their major version (the first number) must be the same as the live database's, or higher. An older `pg_dump` stops with "server version mismatch"; this happened on the test laptop.

1. Read the live database's major version. This only reads:

```bash
psql "<live database address>" -Atc "SHOW server_version"
```

2. Check your tools with `pg_dump --version`. If the major number is lower, install a newer client before you start. This doc does not name the number, because the live version was not checked when it was written (unverified).

3. Start an empty scratch database. Run these from the repo folder, where `compose.yaml` is. A local one is free:

```bash
docker compose up -d --wait
DB=$(docker compose ps -q db)
docker exec "$DB" psql -U repetition -d postgres -c "CREATE DATABASE restore_drill"
```

`DB` holds the container ID. Use the same `$DB` in step 5.

## Steps

1. Take the backup. Use the live Supabase address for `DATABASE_URL` (see `docs/DEPLOY.md`, section C):

```bash
DATABASE_URL="<live database address>" deploy/backup.sh
```

   It prints `wrote backup-<date>.dump`. Write down the time it took.

2. Count what is in the live database, so you can compare. Read only:

```bash
psql "<live database address>" -c "SELECT (SELECT count(*) FROM users) AS users, (SELECT count(*) FROM schema_migrations) AS migrations"
```

3. Restore into the scratch database:

```bash
RESTORE_URL="postgres://repetition:repetition@localhost:5432/restore_drill?sslmode=disable" deploy/restore-test.sh backup-<date>.dump
```

4. Count again in the scratch database with the same query, using the scratch address.

5. Clean up: delete the scratch database and the dump file if it holds real student data.

```bash
docker exec "$DB" psql -U repetition -d postgres -c "DROP DATABASE restore_drill"
```

## Checked so far

**The drill has not been run yet.** It was tried once on a laptop on 2026-11-16 and stopped at the version mismatch above. Cris must run it once, all the way through, before the first migration goes to the live database. Write the result in the Record table below.

## What pass looks like

- No error lines in step 3.
- `migrations` is not 0, and the two counts in steps 2 and 4 match (the live one may be a little higher if students used the app between steps).
- Total time from step 1 to step 4 is written below. The G3 aim is under 30 minutes (unverified target, Cris may change it).

## If it fails

Copy everything on your screen to Cris and stop. Do not retry against the live database.

## Record

| Date | Backup size | Backup time | Restore time | Counts match | Done by |
|------|-------------|-------------|--------------|--------------|---------|
|      |             |             |              |              |         |

Unverified: how long Supabase keeps its own automatic backups, and whether it offers a point-in-time restore. Check the Supabase dashboard and write the answer here: ______
