# Requirements

The live checklist is [docs/progress.md](docs/progress.md). Do not copy items into this file.

A requirement is met only when all of these are true:

- its checkbox in `docs/progress.md` is `[x]`
- the matching code, test, or document is in the repo
- `go test ./...` passes

Do not start a later stage while the current stage still has open items. Stage 1 stays in memory. Do not add PostgreSQL, Gin, Redis, Kafka, Docker, real login, or real payment and delivery until their stages. Gin is required after PostgreSQL.
