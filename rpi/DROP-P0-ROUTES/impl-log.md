# DROP-P0-ROUTES (issue #186)

Deleted: GET/POST /v1/subjects, POST /v1/plan/generate, GET /v1/analytics/further-planning, GET /v1/reviews/due, GET /v1/teach/sessions/{id}/report.

Proof of no callers: `git grep` over web/, e2e/, cmd/, eval/, scripts/, docs/TESTING.md found only web/playwright.config.ts (readiness URL, moved to /healthz) and a path string in cmd/api/web_test.go (now /v1/courses).

Kept: listSubjects and createSubject handlers and the Subjects dep. /v1/courses still uses them.
Loop tests (DB-backed, need DATABASE_URL) now call the planner, scheduler and ReportReader directly instead of the removed routes. Not run here: no database.

Follow-up (internal/domain, not touched): Planner, ReportReader, DueItem, FurtherPlanning, SubjectProgress, ConceptProgress are now used by little or nothing outside tests.
