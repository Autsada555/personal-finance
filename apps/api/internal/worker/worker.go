package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/srkcp/personal-finance/apps/api/internal/ledger"
)

type Job struct {
	ID             uuid.UUID
	UserID         *uuid.UUID
	Type           string
	PayloadVersion int
	Payload        json.RawMessage
	AttemptCount   int
	MaxRetries     int
}

type Queue interface {
	ScheduleDueRecurring(context.Context, time.Time) error
	ScheduleBillReminders(context.Context, time.Time) error
	Claim(context.Context, time.Time, time.Duration) (*Job, error)
	Complete(context.Context, uuid.UUID, time.Time) error
	Fail(context.Context, Job, error, time.Time) error
}

type Handler func(context.Context, Job) error

type Runner struct {
	queue    Queue
	handlers map[string]Handler
	logger   *slog.Logger
	now      func() time.Time
}

func NewRunner(queue Queue, handlers map[string]Handler, logger *slog.Logger) Runner {
	return Runner{queue: queue, handlers: handlers, logger: logger, now: time.Now}
}

func (r Runner) Run(ctx context.Context, pollInterval time.Duration) error {
	if pollInterval <= 0 {
		pollInterval = 2 * time.Second
	}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		if err := r.runOnce(ctx); err != nil && !errors.Is(err, context.Canceled) {
			r.logger.Error("worker iteration failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (r Runner) runOnce(ctx context.Context) error {
	now := r.now().UTC()
	if err := r.queue.ScheduleDueRecurring(ctx, now); err != nil {
		return fmt.Errorf("schedule recurring transactions: %w", err)
	}
	if err := r.queue.ScheduleBillReminders(ctx, now); err != nil {
		return fmt.Errorf("schedule bill reminders: %w", err)
	}
	job, err := r.queue.Claim(ctx, now, 5*time.Minute)
	if err != nil || job == nil {
		return err
	}
	handler, exists := r.handlers[job.Type]
	if !exists {
		err = fmt.Errorf("unsupported job type %q", job.Type)
	} else {
		err = handler(ctx, *job)
	}
	if err != nil {
		return r.queue.Fail(ctx, *job, err, now)
	}
	return r.queue.Complete(ctx, job.ID, now)
}

func Backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	seconds := math.Pow(2, float64(attempt-1))
	if seconds > 3600 {
		seconds = 3600
	}
	return time.Duration(seconds) * time.Second
}

type PostgresQueue struct {
	pool *pgxpool.Pool
}

func NewPostgresQueue(pool *pgxpool.Pool) *PostgresQueue {
	return &PostgresQueue{pool: pool}
}

func (q *PostgresQueue) ScheduleDueRecurring(ctx context.Context, now time.Time) error {
	_, err := q.pool.Exec(ctx, `
		INSERT INTO jobs (user_id,job_type,payload_version,payload,status,max_retries,next_attempt_at,idempotency_key)
		SELECT r.user_id,'recurring_transaction',1,
		       jsonb_build_object('recurring_id',r.id,'user_id',r.user_id,'scheduled_date',r.next_run_date,'input',r.template),
		       'queued',5,$1,'recurrence:' || r.id::text || ':' || r.next_run_date::text
		FROM recurring_transactions r
		WHERE r.status='active' AND r.next_run_date <= ($1 AT TIME ZONE r.timezone)::date
		  AND (r.end_date IS NULL OR r.next_run_date <= r.end_date)
		ON CONFLICT (job_type,idempotency_key) DO NOTHING`, now)
	return err
}

func (q *PostgresQueue) ScheduleBillReminders(ctx context.Context, now time.Time) error {
	_, err := q.pool.Exec(ctx, `
	WITH candidates AS (
		SELECT b.id,b.user_id,b.name,b.amount,b.currency_code,b.due_date,offsets.days_before
		FROM bills b JOIN users u ON u.id=b.user_id
		CROSS JOIN (VALUES(7),(3),(1),(0)) AS offsets(days_before)
		WHERE b.status IN('upcoming','due') AND b.due_date=(($1 AT TIME ZONE u.timezone)::date+offsets.days_before)
	)
	INSERT INTO jobs(user_id,job_type,payload_version,payload,status,max_retries,next_attempt_at,idempotency_key)
	SELECT user_id,'bill_reminder',1,jsonb_build_object('bill_id',id,'name',name,'amount',amount::text,'currency_code',currency_code,'due_date',due_date,'days_before',days_before),'queued',5,$1,'bill-reminder:'||id::text||':'||due_date::text||':'||days_before::text
	FROM candidates ON CONFLICT(job_type,idempotency_key) DO NOTHING`, now)
	if err != nil {
		return err
	}
	_, err = q.pool.Exec(ctx, `UPDATE bills b SET status=CASE WHEN b.due_date<(now() AT TIME ZONE u.timezone)::date THEN 'overdue' ELSE 'due' END,updated_at=now() FROM users u WHERE u.id=b.user_id AND b.status IN('upcoming','due','overdue') AND b.due_date<=(now() AT TIME ZONE u.timezone)::date`)
	return err
}

func (q *PostgresQueue) Claim(ctx context.Context, now time.Time, lease time.Duration) (*Job, error) {
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var job Job
	var userID *uuid.UUID
	err = tx.QueryRow(ctx, `
		WITH candidate AS (
			SELECT id FROM jobs
			WHERE ((status='queued' AND next_attempt_at <= $1) OR (status='running' AND locked_until < $1))
			  AND attempt_count < max_retries
			ORDER BY next_attempt_at,id
			FOR UPDATE SKIP LOCKED LIMIT 1
		)
		UPDATE jobs j SET status='running',attempt_count=attempt_count+1,locked_until=$2
		FROM candidate c WHERE j.id=c.id
		RETURNING j.id,j.user_id,j.job_type,j.payload_version,j.payload,j.attempt_count,j.max_retries`, now, now.Add(lease)).Scan(
		&job.ID, &userID, &job.Type, &job.PayloadVersion, &job.Payload, &job.AttemptCount, &job.MaxRetries)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, tx.Commit(ctx)
	}
	if err != nil {
		return nil, err
	}
	job.UserID = userID
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &job, nil
}

func (q *PostgresQueue) Complete(ctx context.Context, jobID uuid.UUID, now time.Time) error {
	command, err := q.pool.Exec(ctx, `UPDATE jobs SET status='completed',completed_at=$1,locked_until=NULL,last_error=NULL WHERE id=$2 AND status='running'`, now, jobID)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return errors.New("job completion lease was lost")
	}
	return nil
}

func (q *PostgresQueue) Fail(ctx context.Context, job Job, cause error, now time.Time) error {
	status := "queued"
	if job.AttemptCount >= job.MaxRetries {
		status = "failed"
	}
	message := strings.TrimSpace(cause.Error())
	if len(message) > 500 {
		message = message[:500]
	}
	_, err := q.pool.Exec(ctx, `UPDATE jobs SET status=$1,last_error=$2,next_attempt_at=$3,locked_until=NULL WHERE id=$4`, status, message, now.Add(Backoff(job.AttemptCount)), job.ID)
	return err
}

type RecurringHandler struct {
	pool   *pgxpool.Pool
	ledger ledger.Service
}

type BillReminderHandler struct{ pool *pgxpool.Pool }

func NewBillReminderHandler(pool *pgxpool.Pool) BillReminderHandler {
	return BillReminderHandler{pool: pool}
}
func (h BillReminderHandler) Handle(ctx context.Context, job Job) error {
	var payload struct {
		BillID     uuid.UUID `json:"bill_id"`
		Name       string    `json:"name"`
		Amount     string    `json:"amount"`
		Currency   string    `json:"currency_code"`
		DueDate    string    `json:"due_date"`
		DaysBefore int       `json:"days_before"`
	}
	if job.PayloadVersion != 1 || job.UserID == nil || json.Unmarshal(job.Payload, &payload) != nil || payload.BillID == uuid.Nil || strings.TrimSpace(payload.Name) == "" {
		return errors.New("bill reminder payload is invalid")
	}
	title := "Bill due"
	if payload.DaysBefore > 0 {
		title = fmt.Sprintf("Bill due in %d days", payload.DaysBefore)
	}
	body := fmt.Sprintf("%s · %s %s · due %s", payload.Name, payload.Amount, payload.Currency, payload.DueDate)
	key := fmt.Sprintf("bill-reminder:%s:%s:%d", payload.BillID, payload.DueDate, payload.DaysBefore)
	_, err := h.pool.Exec(ctx, `INSERT INTO notifications(user_id,notification_type,title,body,scheduled_at,delivered_at,idempotency_key) VALUES($1,'bill_reminder',$2,$3,$4,$4,$5) ON CONFLICT(user_id,idempotency_key) DO NOTHING`, *job.UserID, title, body, time.Now().UTC(), key)
	return err
}

func NewRecurringHandler(pool *pgxpool.Pool, ledgerService ledger.Service) RecurringHandler {
	return RecurringHandler{pool: pool, ledger: ledgerService}
}

func (h RecurringHandler) Handle(ctx context.Context, job Job) error {
	var payload struct {
		RecurringID   uuid.UUID                     `json:"recurring_id"`
		UserID        uuid.UUID                     `json:"user_id"`
		ScheduledDate string                        `json:"scheduled_date"`
		Input         ledger.CreateTransactionInput `json:"input"`
	}
	if job.PayloadVersion != 1 || json.Unmarshal(job.Payload, &payload) != nil || payload.RecurringID == uuid.Nil || payload.UserID == uuid.Nil {
		return errors.New("recurring job payload is invalid")
	}
	payload.Input.TransactionDate = payload.ScheduledDate
	transaction, err := h.ledger.CreateTransaction(ctx, payload.UserID, "recurrence:"+payload.RecurringID.String()+":"+payload.ScheduledDate, payload.Input)
	if err != nil {
		return err
	}
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO recurrence_executions (recurring_transaction_id,user_id,scheduled_local_date,transaction_id)
		VALUES ($1,$2,$3,$4) ON CONFLICT (recurring_transaction_id,scheduled_local_date) DO NOTHING`,
		payload.RecurringID, payload.UserID, payload.ScheduledDate, transaction.ID); err != nil {
		return err
	}
	command, err := tx.Exec(ctx, `
		UPDATE recurring_transactions
		SET last_run_date=$1,
		    next_run_date=CASE frequency WHEN 'daily' THEN $1::date+1 WHEN 'weekly' THEN $1::date+7 WHEN 'monthly' THEN ($1::date+INTERVAL '1 month')::date WHEN 'yearly' THEN ($1::date+INTERVAL '1 year')::date ELSE next_run_date END,
		    updated_at=now()
		WHERE id=$2 AND user_id=$3 AND next_run_date=$1::date`, payload.ScheduledDate, payload.RecurringID, payload.UserID)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM recurrence_executions WHERE recurring_transaction_id=$1 AND scheduled_local_date=$2)`, payload.RecurringID, payload.ScheduledDate).Scan(&exists); err != nil || !exists {
			return errors.New("recurring schedule state changed unexpectedly")
		}
	}
	return tx.Commit(ctx)
}
