# Implementation Status

## Current Phase

Verification and production-readiness hardening. The native API, web, and optional AI service build and their available tests pass. The next gate is fresh PostgreSQL/Docker runtime and end-to-end verification on a Docker-enabled Linux host.

## Completed

- Repository foundation, pinned dependency manifests, environment validation, editor/Git hygiene, Make targets, CI, multi-stage images, development/production Compose, Nginx gateway, Terraform deployment contract, and operational documentation.
- Six reversible PostgreSQL migration pairs covering identity, sessions, login/audit history, financial data, planning, portfolio, tax, imports, jobs, notifications, manual security prices, debt constraints, import idempotency, and investment-event constraints.
- Go API/worker foundation with graceful shutdown, structured logging, request IDs, strict single-value JSON decoding, stable safe errors, CORS/security headers, Prometheus request metrics, health/readiness, and bounded fixed-window rate limiting.
- Identity lifecycle: Argon2id password hashing; registration and built-in categories; login history with hashed IP data; short-lived JWT access credentials; opaque hashed rotating refresh tokens; token-family reuse revocation; CSRF; login/logout/logout-all; password reset/change; email verification; active-session list/revoke; and confirmed soft account deletion. STARTTLS SMTP and disabled email adapters are available.
- Server-side user ownership on accounts, categories, transactions, transfers, planning records, portfolio records, imports, exports, notifications, and tax estimates.
- Exact-decimal ledger accounts, balances, income, expenses, refunds, adjustments, splits, voids, same-/multi-currency transfers, archived-account behavior, category compatibility, cumulative refund limits, transactional audit writes, and idempotency keys.
- Per-currency dashboard reporting for assets, liabilities, net worth, cash, monthly income, gross/refunded/net expenses, savings, and savings rate using the user's timezone.
- Planning creation/list flows for budgets, goals/contributions, bills/payment links, subscriptions, debts/payments, and manually valued assets, with database-backed debt allocation/principal constraints.
- Portfolio securities, investment events, account-scoped sell availability, timestamped manual prices, split adjustments, FIFO holdings/cost basis, realized gains, and current manual valuation.
- Versioned tax schema `1.0`: active-rule selection, strict numeric semantic-version ordering, source/reviewer/verification gates, classification allow-lists, exact progressive brackets, caps, credits, withholding, configured rounding, provenance-rich result, input/result snapshots, mandatory disclaimer, and no embedded jurisdiction law.
- Atomic CSV preview/confirmation with exact-money validation, row decisions, file/row idempotency, and repeatable-read private JSON export.
- Deterministic spending, emergency-fund, amortization, and debt-payoff calculators.
- Durable PostgreSQL worker leasing/retry/backoff, idempotent recurring-transaction materialization, timezone-aware bill reminders, and database notifications.
- Responsive Thai-first React UI for authentication, dashboard, accounts, transactions and transfers, planning, portfolio, CSV import, and private export.
- Optional FastAPI explanation service with disabled, local-template, and OpenAI-compatible providers; it fails closed when disabled/unconfigured and has no database credentials.
- PostgreSQL/storage backup and confirmation-gated restore scripts, Prometheus scrape configuration, Grafana data-source provisioning, security policy, runbook, production checklist, OpenAPI path inventory, and source-of-truth architecture/financial/tax documentation.
- CI gates for Go format/vet/race tests/build/vulnerability scan, real PostgreSQL migration up/down/up, web install/audit/peer/lint/test/build, AI frozen sync/lint/test/compile/audit, and container builds.

## Tested

Verified on 24 August 2026:

- `gofmt -l .` returned no files.
- `go test "-coverprofile=coverage.out" "./..."` passed every Go package test. Domain coverage included finance `80.2%`, tax `60.2%`, HTTP platform `76.1%`, and health `100%`; transport/entrypoint and database-only adapters remain lower or unmeasured without integration tests.
- `go vet ./...` passed.
- `go build ./...` passed.
- A pinned `govulncheck v1.1.4` binary reported zero called vulnerabilities after upgrading Go to `1.26.6`, `pgx` to `5.9.2`, `quic-go` to `0.59.1`, and `x/text` to `0.39.0`. It reported one advisory in a required module that no imported package or code path calls.
- `pnpm peers check`, `pnpm lint`, `pnpm test`, and `pnpm build` passed. Vitest ran 2 tests; Vite built 1,977 modules with a `469.30 kB` JavaScript bundle (`142.28 kB` gzip).
- `pnpm audit --audit-level high` reported no known vulnerabilities.
- `uv sync --frozen`, `uv run ruff check .`, `uv run pytest`, and `uv run python -m compileall -q app` passed. Pytest ran 4 tests.
- `uv run --with pip-audit==2.10.1 pip-audit` reported no known third-party vulnerabilities; the local project itself is correctly skipped because it is not a PyPI distribution.
- `pglast` parsed all 12 PostgreSQL up/down migration files.
- PyYAML parsed CI, both Compose files, Prometheus, and Grafana provisioning; `openapi-spec-validator` validated `docs/openapi.yaml`; `python-hcl2` parsed all Terraform files.
- PowerShell's parser accepted both backup and restore scripts.
- All repository Markdown links resolved, fenced blocks balanced, and required status headings were present.

The Go race detector was attempted but could not run on this workstation because its Go environment has `CGO_ENABLED=0` and no C compiler. CI runs the race-enabled command on Linux.

## In Progress

No source edit is currently half-complete. The repository is ready for the runtime verification phase described under **Next Exact Action**.

## Remaining

- Run Compose semantic validation, build every image, apply migrations to a fresh PostgreSQL instance, start the complete stack, and execute health/readiness and browser smoke tests. Docker, PostgreSQL client/server, Nginx, and Terraform CLIs are unavailable on this workstation, so those runtime claims are not marked verified.
- Execute the new CI workflow remotely; the PostgreSQL migration and container jobs are configured but have not run in this local session.
- Add PostgreSQL-backed integration/API tests and Playwright end-to-end tests for cross-user denial, auth refresh/reuse, account/income/expense, transfer net-worth invariance, refund/split validation, planning payments, import retry deduplication, export isolation, and a fictional configured tax estimate.
- Add an externally sourced and independently reviewed jurisdiction rule set before enabling real tax estimates. No Thai or other legal rule is currently bundled or active.
- Add the tax/classification UI, per-input tax provenance/warnings, field-level source links, canonical checksum recomputation, effective-date activation policy, and independent rule approval/activation tooling.
- Add Go API orchestration for authenticated, allow-listed, user-scoped AI tools. The AI service currently remains an internal standalone boundary rather than an end-user workflow.
- Implement receipt/tax-document storage, content MIME checks, malware scanning, ownership-checked downloads, and OCR before enabling binary uploads. The storage volume/driver configuration is reserved only.
- Implement automatic exchange-rate and market-data adapters; manual transfer rates and manual security prices are the current fallback.
- Add UI for refunds/splits/voids, authentication lifecycle/settings, notifications, calculators, and tax; add edit/archive flows for planning/portfolio records where required.
- Replace the in-memory API rate limiter with a Redis-backed distributed limiter before running multiple API replicas.
- Add worker/database/provider/backup/disk metrics, Grafana dashboards, alert rules/routing, and a tested on-call channel. Current monitoring covers API request metrics and Grafana's Prometheus data source only.
- Schedule encrypted off-host backups and complete a real isolated restore/reconciliation drill. The scripts exist and parse but were not executed here.
- Perform accessibility, responsive-browser, load, retention/privacy, deployment firewall/TLS, image scanning, and production checklist review.

## Known Failures

None currently known in the verified native test/build paths.

Verification limitation: `go test -race ./...` cannot run locally because CGO/C compiler support is absent. Docker/Compose, PostgreSQL runtime, Nginx, Terraform, backup/restore, and full end-to-end execution are unverified locally because those executables/services are unavailable.

## External Credentials Needed

Optional credentials do not block core finance:

- AI provider API key and model only for the external explanation adapter; disabled/local modes need none.
- SMTP host/from/authentication only for real password/verification email delivery.
- OCR provider credentials after OCR/upload support is implemented.
- Market-data provider credentials after an automatic price adapter is implemented; manual prices remain supported.
- Exchange-rate provider credentials after an automatic rate adapter is implemented; explicit manual transfer rates remain supported.
- Private object-storage credentials after the binary storage adapter is implemented; the current JSON export streams directly.

Production deployment also requires independently generated JWT, PostgreSQL, Grafana, TLS, backup-encryption, and any infrastructure secrets. These are deployment secrets, not optional feature blockers.

## Last Verified Commands

Run from their respective application directories on 24 August 2026:

```powershell
# apps/api
gofmt -l .
go test "-coverprofile=coverage.out" "./..."
go vet ./...
go build ./...
govulncheck.exe ./...

# apps/web
pnpm peers check
pnpm lint
pnpm test
pnpm build
pnpm audit --audit-level high

# apps/ai-service
uv sync --frozen
uv run ruff check .
uv run pytest
uv run python -m compileall -q app
uv run --with pip-audit==2.10.1 pip-audit
```

Results: all commands above passed; both dependency audits and the called-code Go vulnerability scan were clean.

Repository-level static validation also passed for all 12 migration SQL files, 5 deployment/monitoring YAML files, OpenAPI, Terraform HCL, both PowerShell scripts, and Markdown links/fences/headings.

Unavailable locally and therefore not claimed as passed:

```bash
go test -race ./...
docker compose config --quiet
docker compose build
docker compose up -d
go run ./cmd/migrate up
```

## Next Exact Action

On a Docker-enabled Linux host with Compose v2.24.4 or newer, copy `.env.example` to `.env`, replace every production/development secret as appropriate, then run `docker compose config --quiet`, `docker compose build`, `docker compose up -d`, and verify `/health` plus `/ready`. Register two synthetic users and execute PostgreSQL-backed smoke tests proving User A cannot read User B data, same-user transfers preserve per-currency net worth, repeated CSV confirmation creates no duplicates, and a fictional externally marked test rule produces a persisted tax estimate. Then run backup and isolated restore/reconciliation, record exact results here, and fix every failure before starting UI expansion.
