# Production Checklist

Do not expose the application publicly until every required item is checked and evidenced. Optional-provider rows may be marked not applicable when the feature flag is disabled.

## Domain and network

- [ ] Domain ownership and renewal are controlled.
- [ ] DNS points only to the intended host/CDN.
- [ ] HTTPS uses a valid automatically renewed certificate.
- [ ] HTTP redirects to HTTPS; HSTS is enabled only after HTTPS is proven.
- [ ] Firewall exposes only required ingress (normally 80/443 and restricted administration).
- [ ] PostgreSQL, Redis, AI, metrics, and object storage are not public.

## Secrets and configuration

- [ ] `APP_ENV=production`.
- [ ] Unique high-entropy JWT secret replaces the example value.
- [ ] `COOKIE_SECURE=true` and `WEB_ORIGIN` is the exact HTTPS origin.
- [ ] Database, Redis, SMTP, object-storage, AI/OCR/rate/market credentials are stored in a secrets system or protected files, not Compose YAML or Git.
- [ ] Disabled optional providers have no unnecessary credentials.
- [ ] Startup validation has been observed to reject unsafe configuration.

## Database and Redis

- [ ] Migrations succeed on an empty database and on a production-like previous schema.
- [ ] Schema constraints/indexes and ownership predicates were reviewed.
- [ ] PostgreSQL storage, connection limits, timezone, and disk alerts are configured.
- [ ] Redis contains no authoritative financial/session/job records and has a memory policy suitable for ephemeral keys.
- [ ] Database and Redis are reachable only on private networks.

## Backup and recovery

- [ ] Automated database and object-storage backups run on schedule.
- [ ] Backups are encrypted, checksummed, access-controlled, and copied off-host.
- [ ] Daily/weekly/monthly retention is configured and capacity-reviewed.
- [ ] A full restore test succeeded and recorded recovery point/time.
- [ ] Restore includes balance reconciliation and private-document access checks.

## Authentication and application security

- [ ] Register/login/refresh/logout/logout-all/password policies pass in production-like HTTPS.
- [ ] Refresh rotation/reuse revocation and CSRF defenses were tested.
- [ ] Cookie domain/path/SameSite/Secure/HttpOnly attributes were inspected.
- [ ] CORS permits only the exact web origin.
- [ ] Rate limits protect login, registration, reset, exports, uploads, AI, and expensive queries.
- [ ] User A cannot access User B accounts, transactions, receipts, exports, or tax data.
- [ ] Upload MIME/size/path controls and malware scanning are configured before uploads are enabled.
- [ ] Security headers, dependency checks, secret scanning, and vulnerability response ownership are established.
- [ ] Logs and metrics were checked for PII/secrets/high-cardinality labels.

## Storage and privacy

- [ ] Object bucket/volume is private by default.
- [ ] Downloads require ownership checks or short-lived signed URLs.
- [ ] Export objects use random IDs, expire, and are removed by retention jobs.
- [ ] Financial/tax data retention, export, and deletion policies were reviewed for the deployment jurisdiction.
- [ ] No external analytics tracker receives private financial activity.

## Email and providers

- [ ] SMTP sender/domain authentication and bounce handling are configured, or email features are disabled.
- [ ] AI/OCR/rate/market providers have explicit feature flags, timeouts, least-privilege keys, and truthful unavailable states.
- [ ] External AI receives minimized data only after explicit user action.
- [ ] Manual rate/price workflows remain available when providers are disabled.

## Tax

- [ ] No draft/demo tax rule is active in production.
- [ ] Each active rule set has primary sources, checksum, independent reviewer/approver, version, and verification date.
- [ ] Bracket boundaries, caps, credits, withholding, version selection, and golden official examples pass.
- [ ] UI/export displays jurisdiction, year, rule version, verification date, completeness, assumptions, and disclaimer.
- [ ] A qualified reviewer approved production activation; the app does not claim estimates are official.

## Monitoring and operations

- [ ] `/health`, `/ready`, and restricted `/metrics` work.
- [ ] Prometheus/Grafana or equivalent monitors API latency/errors, DB pool/latency, worker queue age/failures, disk, and backups.
- [ ] Alerts route to an owned response channel and have tested runbooks.
- [ ] Structured logs have retention, access controls, clock synchronization, and request/job correlation.
- [ ] On-call operators can inspect/retry failed jobs safely.

## Release

- [ ] Frontend lint/test/build, Go tests/vet/build, Python lint/tests/compile, and container builds pass in CI.
- [ ] Required checks block deployment on failure.
- [ ] Dependency and base-image versions were reviewed for support/security.
- [ ] Release images are immutable and rollback artifacts are retained.
- [ ] Fresh database migrate/seed/start and critical E2E flows pass.
- [ ] Production smoke test verifies registration/login, account, income, expense, dashboard, transfer/net-worth invariance, bill payment, import deduplication, and tax estimate where enabled.
- [ ] [Implementation Status](implementation-status.md) contains no unresolved critical failure.

