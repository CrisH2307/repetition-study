1. StudyState queues its 4 queries in one pgx.Batch (same SQL, same ordering, same nil-versus-empty handling).
2. Add SendBatch to store.DB and planner.DB (both are satisfied by pgxpool).
3. Re-run cmd/loadtest at 50, 200, 500 users, before and after, two runs each.
