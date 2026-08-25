# Security Policy

## Reporting a vulnerability

Do not open a public issue for a suspected vulnerability or include real financial data, credentials, tokens, cookies, receipts, database dumps, or tax documents in a report. Contact the repository owner through a private channel and include the affected version, impact, reproduction steps using synthetic data, and any proposed mitigation. The owner should acknowledge the report, establish severity and scope, preserve evidence, and coordinate a fix and disclosure timeline.

This repository does not currently publish a security-support SLA or public bounty program. Deployers remain responsible for operating-system, container-runtime, network, and provider security.

## Security model

- Passwords use Argon2id and are never logged or stored in plaintext.
- Browser authentication uses a short-lived signed access token and a random refresh token. Only the refresh-token hash is stored. Rotation, revocation, reuse detection, logout, and logout-all are enforced against PostgreSQL session state.
- Authentication cookies are `HttpOnly` where appropriate, `SameSite=Lax`, and `Secure` in production. Mutating cookie-authenticated requests require a double-submit CSRF token. Production configuration rejects an insecure cookie or HTTP web origin.
- Every private query includes the authenticated `user_id`; resource IDs alone never grant access. Cross-user misses use safe not-found/unauthorized responses.
- PostgreSQL is authoritative for financial data. Redis is limited to reconstructible operational state.
- Financial arithmetic uses exact decimals and database `NUMERIC` values. Transfers and ledger writes use database transactions, ownership checks, and constraints.

## Secrets and encryption assumptions

No real secret belongs in Git, images, Compose files, browser bundles, logs, or backups. Production secrets must come from a protected secrets system or permission-restricted environment file and must be independently generated per environment. Rotate JWT, database, SMTP, storage, and optional-provider credentials after suspected exposure; revoking all sessions is required after an authentication-key incident.

TLS is expected at the public reverse proxy. PostgreSQL/Redis must remain on a private network and production database/storage encryption at rest is the deployer's responsibility. Field-level encryption is not currently implemented; host, volume, snapshot, and backup encryption therefore form part of the security boundary.

## Privacy, logging, and providers

The application includes no external analytics tracker. Logs contain request/job correlation and operational metadata, not authorization headers, cookies, passwords, tokens, account identifiers, document bodies, or financial values. Error responses never expose SQL, stack traces, filesystem paths, or secrets.

AI, OCR, email, market-data, and exchange-rate providers are optional. Core finance remains available when they are disabled. External AI may receive only minimized backend-calculated tool results following an explicit user request; it has no database credentials and must not receive bank identifiers or documents unless an authorized feature specifically requires them.

## Imports, exports, uploads, and deletion

CSV import is size/row bounded, extension checked, ownership scoped, precision validated without silent rounding, previewed before commit, checksum-deduplicated, and committed with stable per-row idempotency. Authenticated user export streams a random-named, no-store JSON snapshot and excludes password/session secrets. Account deletion requires reauthentication and exact confirmation, revokes sessions, and soft-deletes login identity while retaining financial/audit integrity.

Receipt/tax-document upload is not yet enabled. Before enabling it, implementations must add content-based MIME validation, random private object keys, ownership-checked downloads or short-lived signed URLs, size limits, malware scanning, and reviewed retention. Generated asynchronous export artifacts, if later introduced, must expire and remain private.

## Backups and incidents

Backups contain sensitive data. Encrypt them, restrict access, keep checksums, copy them off-host, and test restoration. On an incident: isolate ingress, preserve evidence and audit logs, scope affected users/resources, rotate credentials, revoke sessions, restore only trusted artifacts, reconcile ledger balances, and follow applicable notification requirements. See the [Operations Runbook](docs/runbook.md) and [Production Checklist](docs/production-checklist.md).

## Deployment hardening

Before public deployment, complete every applicable item in the [Production Checklist](docs/production-checklist.md), including HTTPS, firewalling, exact CORS origin, rate limits, dependency/container review, private metrics, alerts, off-host recovery testing, ownership/IDOR tests, and independently verified tax rules. Draft or demo tax rules must never be activated as law.
