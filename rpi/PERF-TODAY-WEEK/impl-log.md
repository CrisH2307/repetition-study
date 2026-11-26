# Impl log
Change: StudyState sends its 4 reads (user, courses, concepts, events) in one pgx.Batch. Today and week go from 5 round trips to 2 (session check + batch). SendBatch added to store.DB and planner.DB (pgxpool has it).

Setup: same as rpi/PERF-READS: laptop 10 cores, Postgres 16 in docker (scratch DB), fake model, 500 invites, 50 ms pause, 20 s per run, tool GOMAXPROCS=4, API GOMAXPROCS=2. Two runs each, before = origin/qa binary, after = this branch. Run 1 overlapped a `go test` of internal/store on the same machine for part of the time, so run 2 is the cleaner one. Machine noise is large (before 500 users swung p95 130 to 210 ms).

p95 ms, run 1 / run 2 (p50 and p99 in brackets are run 2):
| users | endpoint | before | after |
|---|---|---|---|
| 50 | today | 13.3 / 14.3 | 7.3 / 8.1 |
| 50 | week | 15.2 / 11.5 | 5.8 / 5.2 |
| 200 | today | 35.7 / 67.3 | 28.7 / 6.3 |
| 200 | week | 32.8 / 60.3 | 21.2 / 5.0 |
| 500 | today | 128 / 209 (p50 73, p99 392) | 61 / 33 (p50 10.6, p99 54) |
| 500 | week | 132 / 221 (p50 73, p99 336) | 61 / 30 (p50 10.5, p99 54) |
| 500 | ALL | 130 / 210 (p50 64, p99 433) | 112 / 59 (p50 12.8, p99 114) |
| 500 | course_view | 149 / 259 | 181 / 95 |
course_view is untouched by this change; its numbers show run noise. 0 errors in all runs.

Result: today and week p95 at 500 users roughly halve or better. Overall p95 in the cleaner run 2 is 59 ms, still over the 50 ms bar, mostly course_view (5 round trips, not in this unit). Not production: one laptop, tool and Postgres share the CPUs.
