# System Architecture

> Status: current modular-monolith architecture plus explicitly labeled target boundaries. Feature completeness and verification constraints remain tracked in [Implementation Status](implementation-status.md).

This document is the source of truth for how `personal-finance` is structured and how its parts communicate. Authoritative financial behavior belongs in [Financial Rules](financial-rules.md), while tax-specific behavior belongs in [Tax Engine](tax-engine.md).

## System Overview

`personal-finance` is a privacy-first personal financial operating system implemented as a modular monolith: one React web client, one Go API codebase with API and worker entrypoints, and an optional Python AI service. PostgreSQL is the system of record. Redis is provisioned and readiness-checked but no correctness currently depends on it; future distributed coordination may use it only for disposable state. The core application remains usable when AI, OCR, email, exchange-rate, and market-data providers are disabled.

Every user-owned record carries a `user_id`. The initial product is single-user in experience, but the storage and authorization model is multi-user-safe from the first migration. The platform records, calculates, analyzes, forecasts, reminds, and explains; it does not move real money, execute trades, submit tax returns, or perform other real-world financial actions.

```mermaid
flowchart LR
    U[Browser] -->|HTTPS| RP[Nginx / reverse proxy]
    RP --> WEB[React static application]
    RP -->|/api/v1| API[Go API modular monolith]
    API --> PG[(PostgreSQL)]
    API -. readiness only .-> REDIS[(Redis)]
    API -. reserved storage path .-> STORE[(Private object storage)]
    API -. future explicit AI requests .-> AI[Python AI service]
    WORKER[Go worker] --> PG
    WORKER -. future coordination .-> REDIS
    WORKER -. future binary jobs .-> STORE
    WORKER -. future AI jobs .-> AI
    WORKER -. optional adapters .-> PROVIDERS[Email / OCR / rates / market data]
    API -. optional adapters .-> PROVIDERS
```

## Major Components

| Component | Responsibility | Authoritative state |
| --- | --- | --- |
| `apps/web` | Responsive React UI, routing, forms, localized presentation, charts, and API orchestration | Browser-only UI state; never authoritative money totals |
| `apps/api` | REST API, authentication, authorization, validation, financial use cases, reporting, imports, exports, and provider ports | Business decisions committed to PostgreSQL |
| `apps/api/cmd/worker` | Durable asynchronous and scheduled work using the API codebase's domain/application packages | Job and result state in PostgreSQL |
| `apps/ai-service` | Optional provider-neutral LLM gateway and explanation layer | No authoritative financial state |
| PostgreSQL | Users, sessions, ledger data, configuration, audit history, jobs, imports, and report snapshots | Primary system of record |
| Redis | Current dependency readiness; reserved for future distributed rate limits, locks, and wake-ups | No authoritative or currently required application state |
| Private storage volume | Reserved local path for future private binary objects | No receipt/document upload is currently enabled; JSON exports stream directly |
| Nginx | Static delivery, API routing, and safe request limits behind deployment-provided TLS | No application state |

The current monorepo separates deployable applications and operational assets:

```text
apps/
  web/
  api/
  ai-service/
infrastructure/
  nginx/
  monitoring/
  scripts/
  terraform/
docs/
```

## Frontend Architecture

The frontend uses React, strict TypeScript, Vite, Tailwind CSS, React Router, TanStack Query, React Hook Form/Zod dependencies, and i18n. The current compact implementation groups routed feature pages under `src/pages`; when features grow, those page modules split into the following feature-oriented target boundaries:

```text
src/
  app/          # bootstrapping, providers, router, layouts
  features/     # accounts, transactions, budgets, tax, etc.
  components/   # reusable presentation primitives
  api/          # generated client, query keys, transport policy
  lib/          # dates, currency display, localization
  stores/       # genuinely client-global state only
```

- Server state is fetched and invalidated with TanStack Query. It is not duplicated into Zustand.
- Forms use React Hook Form with Zod for immediate feedback; the API repeats all security and financial validation.
- The UI formats amounts using the record currency and user locale, but never uses JavaScript floating point to calculate authoritative totals. The backend supplies totals as decimal strings.
- Dates are displayed in the user's timezone (default `Asia/Bangkok`). Reporting filters send explicit local date boundaries so UTC storage cannot shift records between periods.
- Route guards improve navigation but do not authorize access. A user who bypasses the UI still faces server-side ownership checks.
- Thai is the default language and English is the secondary language. Accessibility, keyboard navigation, reduced-motion support, and responsive layouts are component acceptance criteria.

## Backend Architecture

The Go API uses Gin only at the transport edge. Each module follows this dependency direction:

```mermaid
flowchart LR
    H[HTTP handler] --> A[Application service]
    A --> D[Domain model and policies]
    A --> P[Repository / provider ports]
    I[PostgreSQL and provider adapters] -. implement .-> P
    I --> PG[(PostgreSQL)]
```

- **Handlers** decode requests, invoke application services, and map results to stable HTTP responses. They contain no financial rules.
- **Application services** define use cases and transaction boundaries, call domain policies, enforce idempotency, and coordinate repositories.
- **Domain packages** contain financial types, invariants, formulas, and state transitions independent of Gin, GORM, Redis, or provider SDKs.
- **Ports** are narrow interfaces owned by the consuming module. Avoid a generic repository abstraction that hides important queries or locking behavior.
- **Adapters** implement persistence and external providers. GORM may be used for routine mapping; explicit SQL is preferred for aggregates, locking, and performance-critical reports.
- **Cross-cutting middleware** supplies request IDs, authentication, CSRF protection where cookie semantics require it, rate limiting, safe error translation, metrics, and structured logging.

The public REST surface is versioned under `/api/v1`. Successful responses use `{"data": ..., "meta": ...}`; errors use a stable code, safe localized message, and request ID. Raw SQL errors, stack traces, secrets, and filesystem paths never cross the API boundary.

## Module Boundaries

The modular monolith is divided by business capability. Direct access to another module's tables is prohibited except in explicitly reviewed reporting read models. Modules collaborate through application interfaces, immutable identifiers, or domain events recorded in the same database transaction.

| Module | Owns | May depend on |
| --- | --- | --- |
| Identity | Users, credentials, sessions, login history, verification/reset tokens | Notifications, audit |
| Profile | Locale, timezone, base currency, preferences, onboarding | Identity |
| Ledger | Accounts, transactions, transfer groups, splits, categories, tags, merchants | Profile, audit |
| Planning | Budgets, goals, bills, subscriptions, recurring templates | Ledger interfaces, notifications |
| Debt | Debt instruments, payments, amortization simulations | Ledger interfaces |
| Wealth | Assets, liabilities, securities, investment transactions, valuations | Ledger interfaces, market-data port |
| Reporting | Cash flow, savings, net worth, forecasts, snapshots | Read-only interfaces from domain modules |
| Tax | Tax inputs, immutable rule sets, estimates, evidence metadata | Reporting inputs, storage; rules in [Tax Engine](tax-engine.md) |
| Import/Export | Upload sessions, mappings, deduplication decisions, exports | Ledger application interfaces, storage |
| Notifications | Preferences, reminders, delivery attempts | Email/provider ports |
| Assistant | Safe read-only financial tools and AI consent | Explicit query interfaces from other modules |
| Operations | Jobs, audit events, health, metrics, feature flags | Infrastructure ports |

Shared packages may contain identifiers, decimal/currency primitives, clock interfaces, pagination, and error contracts. They must not become a catch-all domain package.

## AI Service Architecture

AI is optional and downstream of deterministic calculations. The target integration exposes a fixed set of user-scoped, read-only tools (for example monthly summary, budget status, upcoming bills, and net worth) and sends only their minimized results to the Python service. The current FastAPI service implements the provider-neutral explanation boundary and disabled/local/external adapters, but the Go API does not yet expose an end-user assistant route or call it. Until that orchestration and authentication are implemented, the AI service must remain on the private network and is not an end-user API.

```mermaid
sequenceDiagram
    actor User
    participant Web
    participant API as Go API
    participant Tools as User-scoped deterministic tools
    participant AI as Python AI service
    participant Provider as AI provider
    User->>Web: Ask a financial question
    Web->>API: Authenticated request + explicit consent
    API->>Tools: Execute allow-listed query as user_id
    Tools-->>API: Computed decimal results
    API->>AI: Minimized context, no credentials/account identifiers
    AI->>Provider: Provider-neutral request
    Provider-->>AI: Explanation
    AI-->>API: Structured response
    API-->>Web: Answer + provenance/limitations
```

The AI service uses a provider interface supporting disabled, local-template, and OpenAI-compatible adapters. It has no database credentials, rejects unknown request fields, accepts only scalar tool-result values, does not calculate authoritative totals, and returns a clear unavailable response when disabled or when the provider fails. Tool-name allow-listing and user-scoped tool execution belong in the future Go orchestration boundary.

## Worker Architecture

The worker is a separate Go process built from shared application/domain packages. PostgreSQL holds and leases durable job records. The current worker polls PostgreSQL; Redis wake-ups or distributed locks are a future optimization and losing Redis cannot lose a job.

Implemented jobs include recurring transaction materialization and timezone-aware bill reminders. The durable schema is ready for later budget alerts, OCR, asynchronous exports, AI work, provider refreshes, and operational tasks. Each job has a stable type, JSON payload schema version, status, attempt count, retry ceiling, last error summary, next-attempt time, timestamps, and idempotency key.

Workers claim jobs with bounded leases using database row locking such as `FOR UPDATE SKIP LOCKED`. Completion commits output and job status atomically when possible. Retries use exponential backoff with jitter and never retry forever. Permanent failures move to a reviewable failed state. Recurring occurrences, reminders, imports, and provider callbacks have database uniqueness constraints so a retry cannot duplicate a financial effect.

```mermaid
flowchart TD
    S[Scheduler or API] -->|insert job + idempotency key| J[(PostgreSQL jobs)]
    J -->|claim with lease| W[Worker]
    W --> D{Execute through application service}
    D -->|success| C[Commit result and completed status]
    D -->|transient failure| R[Increment attempt and set backoff]
    D -->|permanent / exhausted| F[Failed job for operator review]
    REDIS[(Redis, future optimization)] -. wake-up hint / lock .-> W
```

## PostgreSQL

PostgreSQL is authoritative for all durable business data. Persistence rules are:

- UUID primary keys, UTC timestamps, explicit foreign keys, `NOT NULL`, `CHECK`, and scoped `UNIQUE` constraints.
- Every user-owned table includes `user_id`; useful compound indexes begin with `user_id` and then the filter/order columns.
- Version-controlled migrations are the only production schema mechanism. GORM auto-migration is not used in production.
- Exact `NUMERIC` values and decimal libraries are used for money and quantities; authoritative financial calculations never use binary floating point.
- Ledger-sensitive operations use database transactions and, where necessary, row locks or optimistic version columns.
- Financial corrections are void/reversal operations with audit history. Accounts and referenced categories are archived instead of destructively deleted.
- Cached aggregates are derived data, carry an as-of/version marker, and can be rebuilt and reconciled against the ledger.
- Backup scripts create timestamped checksummed `pg_dump` and storage artifacts; deployments must encrypt/copy them off-host and regularly test restore and reconciliation.

Detailed monetary and ledger invariants are defined in [Financial Rules](financial-rules.md).

## Redis

Redis is not a financial system of record. It is currently used only by readiness checks; API rate limiting is a bounded in-memory fixed window suitable for the supported single-API topology, and jobs remain in PostgreSQL. Appropriate future Redis uses are distributed rate-limit counters, short-lived locks, queue wake-ups, ephemeral session-risk signals, and minimized derived caches. Such keys must be namespaced and expire.

The API and worker must tolerate Redis restart. Durable session revocation, job state, idempotency, and ledger data remain in PostgreSQL. Sensitive transaction payloads are not cached by default.

## Storage

The Compose topology reserves a private local storage volume and configuration recognizes local or S3 drivers, but binary upload/download adapters are not implemented. Receipt and tax-document uploads therefore remain disabled. Current personal-data export is a repeatable-read JSON stream from the API and does not create a stored export object.

Before binary uploads are enabled, a `StorageProvider` boundary must add streaming size limits, content-based MIME checks, normalized random keys, checksums, malware-scanning state, retention metadata, and ownership-checked downloads or short-lived signed URLs. The backup scripts already coordinate the reserved storage volume with the PostgreSQL dump so future objects can be recovered consistently.

## Authentication Architecture

Passwords are hashed with Argon2id using centrally configured, upgradeable parameters and a unique salt. The browser receives a short-lived access credential and a rotating refresh credential in `Secure`, `HttpOnly`, appropriately `SameSite` cookies in production. If access tokens are bearer JWTs, only minimal identity/session claims are included; durable session state and refresh-token hashes live in PostgreSQL.

```mermaid
sequenceDiagram
    actor User
    participant Web
    participant API
    participant DB as PostgreSQL
    User->>Web: Submit credentials
    Web->>API: Login + CSRF context
    API->>DB: Load user and password hash
    API->>API: Verify Argon2id; rate-limit; audit
    API->>DB: Create session and hashed refresh-token family
    API-->>Web: Secure cookies + user profile
    Web->>API: Request with access credential
    API->>DB: Validate session/revocation as required
    API-->>Web: User-scoped result
    Web->>API: Refresh after access expiry
    API->>DB: Atomically rotate refresh token
    API-->>Web: New credential pair
```

Refresh reuse revokes the token family. Logout revokes one session; logout-all and password reset revoke every session. Password reset and email verification tokens are single-use, short-lived, stored only as hashes, and reveal no account-existence details. State-changing cookie-authenticated requests use CSRF defenses. Login history records coarse device/security metadata without storing raw secrets.

## Authorization Architecture

Authentication identifies a principal; authorization is enforced inside every application use case and repository query. The non-negotiable query shape is equivalent to `WHERE user_id = :current_user_id AND id = :resource_id`. Caller-supplied `user_id` values are ignored for ownership decisions.

- Child resources are checked through both their own owner and their parent ownership chain.
- Search, aggregates, exports, file downloads, jobs, AI tools, and provider callbacks are user-scoped—not only CRUD endpoints.
- Transfer endpoints verify that both accounts belong to the same current user.
- Administrative capabilities, if introduced, use separate explicit roles and cannot casually inspect financial contents.
- Cross-user denial tests are mandatory for transactions, accounts, receipts, exports, and tax reports.
- Audit records capture security-sensitive mutations without passwords, tokens, document contents, or unnecessary monetary detail.

Future family sharing must use explicit membership and per-resource grants; it must not weaken the base ownership predicate.

## Request Flow

```mermaid
sequenceDiagram
    actor Client
    participant Proxy as Nginx
    participant MW as API middleware
    participant Handler
    participant Service
    participant Domain
    participant Repo
    participant DB as PostgreSQL
    Client->>Proxy: HTTPS /api/v1 request
    Proxy->>MW: Forward with request ID
    MW->>MW: Limits, auth, CSRF, locale, metrics
    MW->>Handler: Valid principal + decoded route
    Handler->>Service: Validated command/query DTO
    Service->>Repo: User-scoped load
    Repo->>DB: Parameterized query
    DB-->>Repo: Rows
    Service->>Domain: Apply policy/invariants
    Domain-->>Service: Result or domain error
    Service-->>Handler: Response DTO
    Handler-->>Client: Stable envelope + request ID
```

Write requests accept an idempotency key where repetition could create duplicate effects. Validation proceeds from transport shape, through ownership and state checks, to domain invariants. Errors are translated once at the boundary and logs are redacted.

## Transaction Flow

A financial transaction is a ledger command, not a direct balance edit. The API validates currency, decimal precision, ownership, account state, dates, splits, and optional idempotency before entering a database transaction. It locks affected rows in stable UUID order, writes the logical transaction and all postings/splits, records an outbox/audit event, then commits. Derived balance caches are updated in the same commit or invalidated for deterministic rebuild.

```mermaid
flowchart TD
    R[Validated command] --> O[Load and authorize every account]
    O --> B[Begin PostgreSQL transaction]
    B --> L[Lock affected accounts in stable order]
    L --> D[Apply financial domain rules]
    D --> W[Write transaction, postings, splits]
    W --> E[Write audit and idempotency result]
    E --> C{Commit}
    C -->|success| I[Return committed result]
    C -->|failure| X[Rollback every write]
```

Transfers always write both account effects and any fee as one unit. A failure on either side rolls back the whole command. Detailed formulas and edge cases are intentionally centralized in [Financial Rules](financial-rules.md).

## Background Job Flow

The current worker scheduler periodically inserts idempotent durable jobs for due recurring transactions and bill reminders. The worker claims, executes, and records the outcome; recurring financial writes pass through the ledger application service. A transactional outbox or post-commit Redis wake-up is a future enhancement for other event-triggered work.

No job may rely on an in-memory timer as its only record. Clock-based selection uses UTC instants derived from the owning user's timezone and preserves the intended local schedule across daylight-saving changes.

## Deployment Architecture

The initial production target is one hardened Linux host running Docker Compose behind Nginx. Only ports 80/443 are public. PostgreSQL, Redis, the worker, and AI service remain on private Compose networks. A CDN/DNS proxy is optional; no Kubernetes cluster is required.

```mermaid
flowchart TB
    INTERNET[Internet] --> DNS[DNS / optional CDN]
    DNS --> NGINX[Nginx :443]
    subgraph HOST[Single Linux host]
      NGINX --> WEB[Web container]
      NGINX --> API[API container]
      API --> PG[(PostgreSQL volume)]
      API --> REDIS[(Redis)]
      API -. reserved mounted volume .-> OBJ[(Private object storage)]
      WORKER[Worker container] --> PG
      WORKER --> REDIS
      AI[AI service container] -->|provider egress only when enabled| EXT[External AI provider]
      API -. future private orchestration .-> AI
      PROM[Prometheus] --> API
      PROM -. future worker metrics .-> WORKER
      GRAF[Grafana] --> PROM
    end
    BACKUP[Encrypted off-host backups] <-->|scheduled copy / restore| PG
    BACKUP <-->|object backup| OBJ
```

Production configuration comes from environment variables or mounted secrets and is validated at startup. The service fails fast on default signing secrets, invalid database configuration, or unsafe production cookie settings. Database migrations run as an explicit one-shot release step before compatible application containers are promoted.

## Docker Architecture

- Web, API, worker, and AI images use pinned multi-stage builds and minimal runtime stages.
- Runtime containers run as non-root where practical, use read-only filesystems where compatible, and receive only required mounts and environment values.
- The worker and API may share a Go build context but have different entrypoints and least-privilege runtime configuration.
- Compose health checks distinguish liveness (`/health`) from readiness (`/ready`); readiness checks required dependencies without revealing credentials.
- Development Compose exposes Nginx, PostgreSQL, and Redis on loopback and reserves private object storage. SMTP uses an externally configured server; no mail-sink container is bundled. Production Compose exposes only Nginx.
- Optional profiles enable AI and monitoring. Core startup does not depend on optional provider credentials.
- PostgreSQL and object data use named volumes; Redis durability is not relied upon for business correctness.

## Monitoring Architecture

Applications emit structured logs containing timestamp, severity, service, environment, request/job ID, route/job type, status, and duration. Logs omit or redact authorization headers, cookies, passwords, tokens, secrets, account identifiers, document contents, and unnecessary financial values.

Prometheus currently scrapes low-cardinality API request count, status, route, and latency metrics; Grafana is provisioned with Prometheus as a data source. Worker, database-pool, provider, backup, and disk metrics, starter dashboards, alert rules, and alert routing remain deployment work. Metric labels must never include user IDs, descriptions, amounts, document names, or other high-cardinality personal data.

Request IDs cross Nginx, API, jobs, and safe client errors. Traces may be added later using OpenTelemetry, with the same redaction rules. Health endpoints are operational signals, not substitutes for synthetic checks or restore tests.

## Future Scaling Strategy

Scaling follows measured bottlenecks while preserving module contracts:

1. Scale stateless web/API/worker replicas behind a load balancer; move sessions, jobs, and locks entirely to shared services.
2. Move PostgreSQL to a managed service with point-in-time recovery, connection pooling, tested failover, and read replicas for non-time-critical reporting.
3. Move Redis and object storage to managed equivalents; serve authorized immutable downloads through short-lived signed URLs and a CDN.
4. Partition or archive high-volume ledger/audit tables by time only after indexes and query plans prove it useful. Keep user scoping in every partition strategy.
5. Build asynchronous reporting read models from a transactional outbox. Accept explicit freshness windows while the ledger remains authoritative.
6. Extract a module into a service only when independent scaling, isolation, or team ownership justifies the operational cost. Tax, AI, imports, and notifications are likely candidates; ledger transactions should remain strongly consistent.
7. Add explicit household/organization tenancy with membership and grants, then row-level security as defense in depth. Do not infer shared access from account relationships.
8. Adopt a container platform, managed secrets, centralized observability, and multi-zone deployment when availability requirements exceed a single-host design.

Any scaling change that alters financial behavior must update [Financial Rules](financial-rules.md); tax changes must update [Tax Engine](tax-engine.md); implementation progress belongs only in [Implementation Status](implementation-status.md).
