package dataexchange

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct{ pool *pgxpool.Pool }

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }
func (s *PostgresStore) OwnsAccount(ctx context.Context, userID, accountID uuid.UUID) (bool, error) {
	var value bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM accounts WHERE user_id=$1 AND id=$2 AND NOT is_archived)`, userID, accountID).Scan(&value)
	return value, err
}
func (s *PostgresStore) CreatePreview(ctx context.Context, item Import, rows []Row) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `INSERT INTO imports(id,user_id,account_id,file_name,file_checksum,profile,status,total_count,successful_count,failed_count,duplicate_count,created_at) VALUES($1,$2,$3,$4,$5,$6,'previewed',$7,0,$8,0,$9)`, item.ID, item.UserID, item.AccountID, item.FileName, item.Checksum, map[string]any{"format": "personal-finance-csv-v1"}, item.TotalCount, item.InvalidCount, item.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrDuplicateFile
		}
		return err
	}
	for _, row := range rows {
		raw, err := json.Marshal(row.Raw)
		if err != nil {
			return err
		}
		normalized, err := json.Marshal(row.Normalized)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO import_rows(import_id,user_id,row_number,raw_row,normalized_row,decision,error_code) VALUES($1,$2,$3,$4,$5,$6,NULLIF($7,''))`, item.ID, item.UserID, row.Number, raw, normalized, row.Decision, row.ErrorCode); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
func (s *PostgresStore) GetImport(ctx context.Context, userID, importID uuid.UUID) (Import, error) {
	var item Import
	err := s.pool.QueryRow(ctx, `SELECT id,user_id,account_id,file_name,file_checksum,status,total_count,CASE WHEN status='confirmed' THEN successful_count ELSE total_count-failed_count-duplicate_count END,failed_count,duplicate_count,created_at FROM imports WHERE user_id=$1 AND id=$2`, userID, importID).Scan(&item.ID, &item.UserID, &item.AccountID, &item.FileName, &item.Checksum, &item.Status, &item.TotalCount, &item.ValidCount, &item.InvalidCount, &item.DuplicateCount, &item.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Import{}, ErrNotFound
	}
	return item, err
}
func (s *PostgresStore) ValidRows(ctx context.Context, userID, importID uuid.UUID) ([]Row, error) {
	rows, err := s.pool.Query(ctx, `SELECT row_number,raw_row,normalized_row,decision,COALESCE(error_code,'') FROM import_rows WHERE user_id=$1 AND import_id=$2 AND decision='valid' ORDER BY row_number`, userID, importID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var item Row
		var rawJSON, normalizedJSON []byte
		if err := rows.Scan(&item.Number, &rawJSON, &normalizedJSON, &item.Decision, &item.ErrorCode); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(rawJSON, &item.Raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(normalizedJSON, &item.Normalized); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
func (s *PostgresStore) MarkConfirmed(ctx context.Context, userID, importID uuid.UUID, count int, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE imports SET status='confirmed',successful_count=$1,confirmed_at=$2 WHERE user_id=$3 AND id=$4 AND status='previewed'`, count, now, userID, importID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE import_rows SET decision='imported' WHERE user_id=$1 AND import_id=$2 AND decision='valid'`, userID, importID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *PostgresStore) Export(ctx context.Context, userID uuid.UUID, now time.Time) ([]byte, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var result string
	err = tx.QueryRow(ctx, `
	SELECT jsonb_build_object(
		'schema_version','1.0','exported_at',$2,
		'profile',(SELECT jsonb_build_object('id',u.id,'email',u.email,'display_name',u.display_name,'timezone',u.timezone,'language',u.language,'default_currency',u.default_currency,'date_format',u.date_format,'created_at',u.created_at) FROM users u WHERE u.id=$1 AND u.deleted_at IS NULL),
		'accounts',(SELECT COALESCE(jsonb_agg(to_jsonb(a)-'user_id' ORDER BY a.created_at,a.id),'[]'::jsonb) FROM accounts a WHERE a.user_id=$1),
		'categories',(SELECT COALESCE(jsonb_agg(to_jsonb(c)-'user_id' ORDER BY c.kind,c.name,c.id),'[]'::jsonb) FROM categories c WHERE c.user_id=$1),
		'transactions',(SELECT COALESCE(jsonb_agg(to_jsonb(t)-'user_id' ORDER BY t.transaction_date,t.id),'[]'::jsonb) FROM transactions t WHERE t.user_id=$1),
		'transaction_splits',(SELECT COALESCE(jsonb_agg(to_jsonb(s)-'user_id' ORDER BY s.created_at,s.id),'[]'::jsonb) FROM transaction_splits s WHERE s.user_id=$1),
		'budgets',(SELECT COALESCE(jsonb_agg(to_jsonb(b)-'user_id' ORDER BY b.created_at,b.id),'[]'::jsonb) FROM budgets b WHERE b.user_id=$1),
		'goals',(SELECT COALESCE(jsonb_agg(to_jsonb(g)-'user_id' ORDER BY g.created_at,g.id),'[]'::jsonb) FROM goals g WHERE g.user_id=$1),
		'goal_contributions',(SELECT COALESCE(jsonb_agg(to_jsonb(gc)-'user_id' ORDER BY gc.created_at,gc.id),'[]'::jsonb) FROM goal_contributions gc WHERE gc.user_id=$1),
		'bills',(SELECT COALESCE(jsonb_agg(to_jsonb(b)-'user_id' ORDER BY b.created_at,b.id),'[]'::jsonb) FROM bills b WHERE b.user_id=$1),
		'subscriptions',(SELECT COALESCE(jsonb_agg(to_jsonb(s)-'user_id' ORDER BY s.created_at,s.id),'[]'::jsonb) FROM subscriptions s WHERE s.user_id=$1),
		'debts',(SELECT COALESCE(jsonb_agg(to_jsonb(d)-'user_id' ORDER BY d.created_at,d.id),'[]'::jsonb) FROM debts d WHERE d.user_id=$1),
		'debt_payments',(SELECT COALESCE(jsonb_agg(to_jsonb(dp)-'user_id' ORDER BY dp.created_at,dp.id),'[]'::jsonb) FROM debt_payments dp WHERE dp.user_id=$1),
		'assets',(SELECT COALESCE(jsonb_agg(to_jsonb(a)-'user_id' ORDER BY a.created_at,a.id),'[]'::jsonb) FROM assets a WHERE a.user_id=$1),
		'securities',(SELECT COALESCE(jsonb_agg(to_jsonb(s)-'user_id' ORDER BY s.created_at,s.id),'[]'::jsonb) FROM securities s WHERE s.user_id=$1),
		'investment_transactions',(SELECT COALESCE(jsonb_agg(to_jsonb(it)-'user_id' ORDER BY it.transaction_date,it.id),'[]'::jsonb) FROM investment_transactions it WHERE it.user_id=$1),
		'tax_records',(SELECT COALESCE(jsonb_agg(to_jsonb(tr)-'user_id' ORDER BY tr.event_date,tr.id),'[]'::jsonb) FROM tax_records tr WHERE tr.user_id=$1),
		'tax_estimates',(SELECT COALESCE(jsonb_agg(to_jsonb(te)-'user_id' ORDER BY te.calculated_at,te.id),'[]'::jsonb) FROM tax_estimates te WHERE te.user_id=$1)
	)::text`, userID, now).Scan(&result)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return []byte(result), nil
}
