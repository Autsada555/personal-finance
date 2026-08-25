# Contributing

## Development workflow

Create a focused branch, keep changes small enough to review, and do not mix unrelated formatting or refactors with financial behavior. Never commit `.env`, credentials, private financial data, receipt files, exports, database dumps, coverage files, or generated build output.

Install the pinned toolchains documented in [README](README.md), copy `.env.example` to `.env`, and use synthetic data only. Run the relevant service locally before submitting a change.

## Source-of-truth documentation

- System/module/deployment changes update [Architecture](docs/architecture.md).
- Financial formulas and invariants update [Financial Rules](docs/financial-rules.md) and deterministic tests in the same change.
- Tax schema/calculation/rule lifecycle changes update [Tax Engine](docs/tax-engine.md). Never activate an unverified jurisdiction rule.
- Actual progress, commands, failures, and the next handoff action update [Implementation Status](docs/implementation-status.md).

Link to another source-of-truth document instead of copying its detailed specification.

## Required checks

```bash
cd apps/api
test -z "$(gofmt -l .)"
go test ./...
go vet ./...
go build ./...

cd ../web
pnpm peers check
pnpm lint
pnpm test
pnpm build

cd ../ai-service
uv run ruff check .
uv run pytest
uv run python -m compileall -q app
```

When Docker is available, also run `docker compose config --quiet`, container builds, an empty-database migration/seed, and relevant API/runtime smoke tests. Record commands actually run in `docs/implementation-status.md`.

## Engineering standards

- Keep HTTP parsing in handlers, orchestration in services, deterministic rules in domain packages, and SQL in explicit user-scoped repositories.
- Use exact decimal strings for money at API boundaries; never introduce floating point into authoritative calculations.
- Every financial record and query must enforce ownership server-side. Add negative User-A/User-B tests for any new resource endpoint.
- Bound collections with pagination/query limits. Treat retries, imports, recurrence, provider callbacks, and ledger-affecting commands as idempotent operations.
- Do not store mutable account balances as authority. Derive them from opening balance and posted, non-void postings.
- Avoid placeholder success paths, production fake data, changing-law constants in application logic, and sensitive logging.
- Keep optional integrations behind interfaces and truthful disabled/unavailable states.

## Database migrations

Use sequential reversible SQL migrations under `apps/api/migrations`. Prefer constraints and foreign keys that reinforce domain invariants. Test both a fresh apply and upgrade path; use expand/migrate/contract for incompatible changes. Never edit an already-released migration or manually alter `schema_migrations` in production.

## Pull requests

Describe the user-visible outcome, security/data-integrity impact, migration/rollback implications, commands and results, documentation updated, and remaining limitations. Required CI must pass. Reviewers should prioritize ownership/IDOR, transaction boundaries, decimal/currency behavior, timezones, log/privacy exposure, and downgrade/recovery safety.
