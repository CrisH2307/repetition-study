# API-HEALTH-DB (#184)
- `Deps.Ping` (a func) is set to `pool.Ping` in `Build`. `/healthz` calls it with a 2s timeout: 200 `{"status":"ok"}`, or 503 `{"status":"database unreachable"}`.
- Nil `Ping` means no database to check (tests, Phase 0 mode): answers 200 as before. `Wire` is unchanged.
- openapi: 503 added to `/healthz`.
- Checked locally with docker Postgres: 200; Postgres stopped gave 503 in 0.5 ms (the pool had a dead connection, so it failed fast); restarted gave 200.
- Unverified: a silent network drop (not a closed connection) would take the full 2s timeout.
