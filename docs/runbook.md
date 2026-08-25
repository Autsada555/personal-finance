# Operations Runbook

This runbook covers the implemented single-host Docker Compose deployment. Architecture decisions are in [System Architecture](architecture.md); current limitations are in [Implementation Status](implementation-status.md).

## Start and stop

```bash
cp .env.example .env
docker compose up -d --build
docker compose ps
curl --fail http://localhost:8080/health
curl --fail http://localhost:8080/ready
```

Graceful stop:

```bash
docker compose stop nginx web api worker
docker compose down
```

`down` does not remove named volumes. Never add `--volumes` during routine shutdown.

## Logs

```bash
docker compose logs --tail=200 api worker migrate
docker compose logs -f --since=10m api worker
```

Correlate requests by `request_id` and jobs by job UUID. Do not paste production logs into public systems without checking redaction. Logs must not contain cookies, authorization values, passwords, secrets, account identifiers, document bodies, or unnecessary amounts.

## Health

- `/health`: liveness only; HTTP 200 when the API event loop is responsive.
- `/ready`: HTTP 200 only when required PostgreSQL/Redis checks pass; failure responses reveal dependency name/status, not connection details.
- `/metrics`: Prometheus endpoint. Restrict it to the internal network; labels contain route templates, never user or financial values.

If liveness fails, inspect API container state and logs. If readiness alone fails, inspect the named dependency before restarting the API.

## Migrations

Apply:

```bash
docker compose run --rm --entrypoint /app/migrate api up
```

Inspect applied versions:

```bash
docker compose exec postgres psql -U personal_finance -d personal_finance -c "TABLE schema_migrations;"
```

Rollback only the latest version after stopping application writes and confirming application compatibility:

```bash
docker compose stop nginx api worker
docker compose run --rm --entrypoint /app/migrate api down
```

Restore a backup instead of chaining destructive rollbacks across multiple data migrations. Never manually edit `schema_migrations`.

## Backup

```powershell
./infrastructure/scripts/backup.ps1
```

This creates a PostgreSQL custom dump, object-storage tar, and SHA-256 checksum file. Copy them to encrypted off-host storage with access controls. `-Prune -RetentionDays 30` prunes only recognized backup artifacts inside the validated repository backup directory and refuses retention below seven days.

Suggested policy: at least seven daily, five weekly, and twelve monthly off-host backups. Retention automation must be reviewed against capacity and recovery requirements.

## Restore test

1. Isolate a non-production host and copy one database dump, matching object archive, and checksums.
2. Verify checksums.
3. Start empty PostgreSQL/Redis/API containers with production-like versions.
4. Run:

```powershell
./infrastructure/scripts/restore.ps1 -Backup ./backups/postgres-<timestamp>.dump -StorageBackup ./backups/storage-<timestamp>.tar -ConfirmRestore
```

5. Run migrations only if restoring into a newer compatible application release.
6. Verify `/ready`, user login, account counts, opening-plus-postings reconciliation, representative receipt access, and worker queue health.
7. Record date, backup age, duration, operator, failures, and achieved recovery point/time.

Production restore follows the same sequence with traffic stopped. Do not reopen traffic until reconciliation succeeds.

## Failed jobs

Inspect without exposing payloads broadly:

```bash
docker compose exec postgres psql -U personal_finance -d personal_finance -c "SELECT id,job_type,status,attempt_count,max_retries,next_attempt_at,left(last_error,120) FROM jobs WHERE status='failed' ORDER BY next_attempt_at DESC LIMIT 50;"
```

Fix the cause before retrying. To retry one reviewed job:

```sql
UPDATE jobs
SET status='queued', attempt_count=0, last_error=NULL, next_attempt_at=now(), locked_until=NULL
WHERE id='<reviewed-job-uuid>' AND status='failed';
```

Idempotency constraints protect recurring financial effects, but operators must still verify the associated transaction/execution before retrying.

## PostgreSQL troubleshooting

```bash
docker compose exec postgres pg_isready -U personal_finance -d personal_finance
docker compose exec postgres psql -U personal_finance -d personal_finance -c "SELECT now(),count(*) FROM pg_stat_activity;"
docker compose exec postgres psql -U personal_finance -d personal_finance -c "SELECT version,applied_at FROM schema_migrations ORDER BY version;"
```

For disk pressure, stop writes, preserve backups, identify volume growth, and expand capacity. Do not delete database files or WAL manually. For lock contention, inspect `pg_stat_activity`/`pg_locks`, identify the application request/job, and prefer cancelling a confirmed stale query over restarting PostgreSQL.

## Redis troubleshooting

```bash
docker compose exec redis redis-cli ping
docker compose exec redis redis-cli info memory
```

Redis loss must not lose ledger, sessions, jobs, or idempotency state. Rate limits/ephemeral coordination may reset. Never flush production Redis merely to address a performance symptom without confirming its current key responsibilities.

## Balance reconciliation

For one reviewed account, compare `opening_balance` with the sum of postings whose parent transaction is `posted`. Pending/void rows are excluded. If a difference appears between the API and this authoritative query, stop balance-cache/report work and preserve the database for diagnosis; do not set a current-balance field.

## Rollback deployment

1. Stop ingress and worker.
2. Determine whether the database migration is backward compatible.
3. If compatible, redeploy the previous immutable images and run health/smoke tests.
4. If incompatible, restore the pre-release backup or apply one reviewed latest migration rollback.
5. Verify auth, ownership, account balances, an atomic transfer, and worker idempotency.
6. Reopen traffic and document the incident.

## Security incident basics

On suspected credential or financial-data exposure: disable ingress, preserve logs/evidence, rotate JWT/provider/database/storage credentials, revoke all sessions, assess affected user/resource scope, restore only from trusted artifacts, and follow applicable notification/legal obligations. Do not destroy evidence or publish sensitive details in issue trackers.

