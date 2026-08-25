# Database

This document describes the implemented PostgreSQL schema. Financial behavior remains authoritative in [Financial Rules](financial-rules.md), tax behavior in [Tax Engine](tax-engine.md), and current verification in [Implementation Status](implementation-status.md).

## Migration model

SQL migrations are embedded from `apps/api/migrations` and applied lexically by `go run ./cmd/migrate up`. Applied versions are recorded in `schema_migrations`. Each migration runs in one PostgreSQL transaction. `down` rolls back only the latest applied version.

Production never uses GORM auto-migration. Release automation must run migrations as a one-shot job before starting the matching API/worker release. Backward-incompatible changes require an expand/migrate/contract sequence.

## Entity relationships

```mermaid
erDiagram
    USERS ||--o{ SESSIONS : owns
    USERS ||--o{ ACCOUNTS : owns
    USERS ||--o{ CATEGORIES : owns
    USERS ||--o{ TRANSACTIONS : owns
    ACCOUNTS ||--o{ TRANSACTION_POSTINGS : receives
    TRANSACTIONS ||--|{ TRANSACTION_POSTINGS : contains
    TRANSACTIONS ||--o{ TRANSACTION_SPLITS : categorizes
    CATEGORIES ||--o{ TRANSACTION_SPLITS : classifies
    TRANSACTIONS ||--o{ TRANSACTION_TAGS : tagged
    TAGS ||--o{ TRANSACTION_TAGS : applies
    TRANSACTIONS o|--o{ TRANSACTIONS : refunds
    USERS ||--o{ BUDGETS : plans
    USERS ||--o{ GOALS : defines
    GOALS ||--o{ GOAL_CONTRIBUTIONS : derives
    USERS ||--o{ BILLS : tracks
    USERS ||--o{ SUBSCRIPTIONS : tracks
    USERS ||--o{ DEBTS : owes
    DEBTS ||--o{ DEBT_PAYMENTS : receives
    USERS ||--o{ ASSETS : values
    USERS ||--o{ SECURITIES : catalogs
    SECURITIES ||--o{ INVESTMENT_TRANSACTIONS : affects
    SECURITIES ||--o{ SECURITY_PRICES : valued_by
    USERS ||--o{ IMPORTS : starts
    IMPORTS ||--o{ IMPORT_ROWS : contains
    TAX_RULE_SETS ||--o{ TAX_ESTIMATES : calculates
    USERS ||--o{ TAX_RECORDS : classifies
    USERS ||--o{ TAX_ESTIMATES : owns
    RECURRING_TRANSACTIONS ||--o{ RECURRENCE_EXECUTIONS : materializes
    USERS ||--o{ JOBS : schedules
```

## Ledger authority

`accounts.opening_balance` plus `transaction_postings.natural_effect` joined to `transactions.status='posted'` is the authoritative balance. There is no directly writable current-balance column. Account `version` changes invalidate derived views/caches.

Transactions contain the user-visible logical event. Postings contain natural-balance effects. A transfer is one transaction with source and destination postings and an optional fee posting. Splits classify the parent amount and have no independent posting effect.

A deferred constraint trigger rejects a non-empty split set unless it contains at least two rows and totals exactly to the parent amount. Composite `(id,user_id)` foreign keys prevent cross-user account/category/transaction associations. Application queries still include `user_id` explicitly.

## Precision

- Money and posted effects: `NUMERIC(28,8)`.
- Exchange rates and investment quantities: `NUMERIC(38,18)`.
- Rates/percentages: explicit decimal columns; never binary floating point.
- Currency codes: up to eight characters to accommodate configured fiat and tracked digital units.
- Dates used for financial periods: PostgreSQL `DATE`; operational times: UTC `TIMESTAMPTZ`.

Input precision and rounding rules are defined in [Financial Rules](financial-rules.md).

## Identity and audit

`users` stores Argon2id hashes and profile defaults. `sessions` stores only SHA-256 refresh-token hashes, token family, expiry, revocation, and minimized device metadata. Password reset and verification tokens are hashed and single-use by schema. Login attempts write a uniform success/failure record; `login_history` stores normalized email, bounded user agent, and a SHA-256 IP digest rather than the raw address. `audit_logs` omits secrets and document contents.

Account deletion reauthenticates, requires exact `DELETE` confirmation, replaces login identity/password material, increments the token version, revokes sessions, records an audit event, and sets `deleted_at`. Financial records remain retained under the inaccessible user UUID so foreign-key and audit integrity are preserved. Physical erasure/anonymization beyond these identity fields requires a separately reviewed jurisdiction-specific retention process.

## Idempotency and jobs

`idempotency_keys` is unique by user, operation, and client key and stores a request hash plus resulting resource. Reusing a key with different input fails. CSV files are unique per user/account/checksum and rows per import/row number. `recurrence_executions` is unique by template/date. `jobs` is durable, lease-claimed with `FOR UPDATE SKIP LOCKED`, retry-bounded, and unique by type/idempotency key. Notifications are unique by user/idempotency key.

Later migrations add debt currency, exact known-payment allocation and aggregate-principal constraints, manual timestamped security prices, import deduplication indexes, and type-specific investment event constraints. These migrations remain reversible and are applied after the initial finance schema.

Redis is not represented because it is not authoritative.

## Index strategy

User-scoped composite indexes support accounts, transaction date/account/category/status, bills by due date, investment history, audits, and active sessions. Partial indexes cover active sessions and claimable jobs. Add indexes only after query-plan evidence; every new report query must be checked with representative cardinality.

## Backups

`infrastructure/scripts/backup.ps1` creates a PostgreSQL custom-format dump and an object-storage archive with SHA-256 checksums. `restore.ps1` requires an explicit confirmation flag. Follow [Runbook](runbook.md) for restore isolation, reconciliation, and reopening traffic.
