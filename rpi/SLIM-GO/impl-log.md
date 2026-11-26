# SLIM-GO impl log

Tool: `deadcode -test ./cmd/... ./internal/...` (golang.org/x/tools), then `git grep` on each hit.

Removed (no callers anywhere, tests, scripts, eval/ or cmd/): `isBudget` (evalcheck), `fakeHandler` (app test), `str` (checker test), `NewAnthropicFromEnv` (llm).

Kept on purpose: `internal/llm/anthropic.go`, `gemini.go`, their models.json entries and the SDK modules. D22 routes the app through OpenRouter, but evalcheck's guard.go and eval_test.go use `*llm.Anthropic`/`*llm.Gemini`, evalcheck accepts `gemini-*`/`claude-*` ids, `real_test.go` and `teach/leak_real_test.go` (NewGeminiFromEnv) build on them, and compose.yaml/.env.example pass the keys. Deleting is a behaviour change, so it is a follow-up.

Follow-ups: (1) drop direct Gemini/Anthropic clients + `internal/deps` + 2 go.mod modules once Cris confirms evalcheck only needs OpenRouter (~300 lines plus tests, touches evalcheck guard and compose.yaml); (2) gofmt `internal/planner/allocate_test.go` (planner/ not mine to touch).
