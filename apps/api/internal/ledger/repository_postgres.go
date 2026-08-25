package ledger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type databaseTX interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type PostgresStore struct {
	pool *pgxpool.Pool
	tx   pgx.Tx
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) database() databaseTX {
	if s.tx != nil {
		return s.tx
	}
	return s.pool
}

func (s *PostgresStore) WithinTransaction(ctx context.Context, fn func(Store) error) error {
	if s.tx != nil {
		return fn(s)
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.Serializable})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	transactional := &PostgresStore{pool: s.pool, tx: tx}
	if err := fn(transactional); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PostgresStore) CreateAccount(ctx context.Context, account Account) error {
	if s.tx == nil {
		return s.WithinTransaction(ctx, func(store Store) error { return store.CreateAccount(ctx, account) })
	}
	_, err := s.tx.Exec(ctx, `
		INSERT INTO accounts (id,user_id,name,account_type,balance_side,currency_code,opening_balance,opening_date,institution,account_identifier_masked,notes,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),NULLIF($10,''),NULLIF($11,''),$12,$12)`,
		account.ID, account.UserID, account.Name, account.Type, account.Side, account.Currency, account.OpeningBalance.String(), account.OpeningDate,
		account.Institution, account.MaskedIdentifier, account.Notes, account.CreatedAt)
	if err != nil {
		return err
	}
	_, err = s.tx.Exec(ctx, `INSERT INTO audit_logs (user_id,actor_user_id,action,resource_type,resource_id) VALUES ($1,$1,'account.create','account',$2)`, account.UserID, account.ID)
	return err
}

func (s *PostgresStore) ListAccounts(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]Account, error) {
	rows, err := s.database().Query(ctx, `
		SELECT a.id,a.user_id,a.name,a.account_type,a.balance_side,a.currency_code,a.opening_balance::text,
		       (a.opening_balance + COALESCE(SUM(p.natural_effect) FILTER (WHERE t.status='posted'),0))::text,
		       a.opening_date,COALESCE(a.institution,''),COALESCE(a.account_identifier_masked,''),COALESCE(a.notes,''),a.is_archived,a.created_at
		FROM accounts a
		LEFT JOIN transaction_postings p ON p.account_id=a.id AND p.user_id=a.user_id
		LEFT JOIN transactions t ON t.id=p.transaction_id AND t.user_id=a.user_id
		WHERE a.user_id=$1 AND ($2 OR NOT a.is_archived)
		GROUP BY a.id
		ORDER BY a.is_archived,a.created_at,a.id`, userID, includeArchived)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var accounts []Account
	for rows.Next() {
		account, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		accounts = append(accounts, account)
	}
	return accounts, rows.Err()
}

func (s *PostgresStore) GetAccount(ctx context.Context, userID, accountID uuid.UUID, forUpdate bool) (Account, error) {
	query := `
		SELECT a.id,a.user_id,a.name,a.account_type,a.balance_side,a.currency_code,a.opening_balance::text,
		       (a.opening_balance + COALESCE((SELECT SUM(p.natural_effect) FROM transaction_postings p JOIN transactions t ON t.id=p.transaction_id WHERE p.account_id=a.id AND p.user_id=a.user_id AND t.status='posted'),0))::text,
		       a.opening_date,COALESCE(a.institution,''),COALESCE(a.account_identifier_masked,''),COALESCE(a.notes,''),a.is_archived,a.created_at
		FROM accounts a WHERE a.user_id=$1 AND a.id=$2`
	if forUpdate {
		if s.tx == nil {
			return Account{}, errors.New("account lock requires database transaction")
		}
		query += ` FOR UPDATE`
	}
	account, err := scanAccount(s.database().QueryRow(ctx, query, userID, accountID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	return account, err
}

func (s *PostgresStore) ArchiveAccount(ctx context.Context, userID, accountID uuid.UUID, now time.Time) error {
	command, err := s.database().Exec(ctx, `UPDATE accounts SET is_archived=true,updated_at=$1,version=version+1 WHERE user_id=$2 AND id=$3 AND NOT is_archived`, now, userID, accountID)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) InsertTransaction(ctx context.Context, write TransactionWrite) error {
	if s.tx == nil {
		return errors.New("financial transaction write requires database transaction")
	}
	t := write.Transaction
	_, err := s.tx.Exec(ctx, `
		INSERT INTO transactions (id,user_id,primary_account_id,transaction_type,amount,currency_code,category_id,transaction_date,posted_at,description,notes,reference,status,source,original_transaction_id,transfer_group_id,exchange_rate,exchange_rate_date,exchange_rate_provider,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULLIF($11,''),NULLIF($12,''),$13,$14,$15,$16,$17,$18,NULLIF($19,''),$20,$20)`,
		t.ID, t.UserID, t.PrimaryAccountID, t.Type, t.Amount.String(), t.Currency, t.CategoryID, t.TransactionDate, t.PostedAt,
		t.Description, t.Notes, t.Reference, t.Status, t.Source, t.OriginalTransactionID, t.TransferGroupID,
		decimalString(write.Rate), write.RateDate, write.RateProvider, t.CreatedAt)
	if err != nil {
		return err
	}
	for _, posting := range write.Postings {
		if _, err := s.tx.Exec(ctx, `INSERT INTO transaction_postings (id,transaction_id,user_id,account_id,natural_effect,currency_code,posting_role) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			posting.ID, t.ID, t.UserID, posting.AccountID, posting.NaturalEffect.String(), posting.Currency, posting.Role); err != nil {
			return err
		}
	}
	for _, split := range write.Splits {
		if _, err := s.tx.Exec(ctx, `INSERT INTO transaction_splits (id,transaction_id,user_id,category_id,amount,notes) VALUES ($1,$2,$3,$4,$5,NULLIF($6,''))`,
			split.ID, t.ID, t.UserID, split.CategoryID, split.Amount.String(), split.Notes); err != nil {
			return err
		}
	}
	if _, err := s.tx.Exec(ctx, `UPDATE accounts SET version=version+1,updated_at=$1 WHERE user_id=$2 AND id=ANY($3)`, t.CreatedAt, t.UserID, postingAccountIDs(write.Postings)); err != nil {
		return err
	}
	_, err = s.tx.Exec(ctx, `INSERT INTO audit_logs (user_id,actor_user_id,action,resource_type,resource_id) VALUES ($1,$1,'transaction.create','transaction',$2)`, t.UserID, t.ID)
	return err
}

func (s *PostgresStore) GetTransaction(ctx context.Context, userID, transactionID uuid.UUID) (Transaction, error) {
	transaction, err := scanTransaction(s.database().QueryRow(ctx, transactionSelect+` WHERE t.user_id=$1 AND t.id=$2`, userID, transactionID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Transaction{}, ErrNotFound
	}
	if err != nil {
		return Transaction{}, err
	}
	transaction.Splits, err = s.listSplits(ctx, userID, transaction.ID)
	return transaction, err
}

func (s *PostgresStore) GetCategoryKind(ctx context.Context, userID, categoryID uuid.UUID) (string, bool, error) {
	var kind string
	var archived bool
	err := s.database().QueryRow(ctx, `SELECT kind,is_archived FROM categories WHERE user_id=$1 AND id=$2`, userID, categoryID).Scan(&kind, &archived)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, ErrNotFound
	}
	return kind, archived, err
}

func (s *PostgresStore) SumPostedRefunds(ctx context.Context, userID, originalID uuid.UUID) (decimal.Decimal, error) {
	var raw string
	err := s.database().QueryRow(ctx, `SELECT COALESCE(sum(amount),0)::text FROM transactions WHERE user_id=$1 AND original_transaction_id=$2 AND transaction_type='refund' AND status='posted'`, userID, originalID).Scan(&raw)
	if err != nil {
		return decimal.Zero, err
	}
	return decimal.NewFromString(raw)
}

func (s *PostgresStore) ListTransactions(ctx context.Context, userID uuid.UUID, limit int) ([]Transaction, error) {
	rows, err := s.database().Query(ctx, transactionSelect+` WHERE t.user_id=$1 ORDER BY t.transaction_date DESC,t.id DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var transactions []Transaction
	for rows.Next() {
		transaction, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		transactions = append(transactions, transaction)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for index := range transactions {
		transactions[index].Splits, err = s.listSplits(ctx, userID, transactions[index].ID)
		if err != nil {
			return nil, err
		}
	}
	return transactions, nil
}

func (s *PostgresStore) VoidTransaction(ctx context.Context, userID, transactionID uuid.UUID, reason string, now time.Time) error {
	if s.tx == nil {
		return s.WithinTransaction(ctx, func(store Store) error { return store.VoidTransaction(ctx, userID, transactionID, reason, now) })
	}
	command, err := s.tx.Exec(ctx, `UPDATE transactions SET status='void',voided_at=$1,void_reason=$2,updated_at=$1 WHERE user_id=$3 AND id=$4 AND status<>'void'`, now, reason, userID, transactionID)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return ErrNotFound
	}
	if _, err := s.tx.Exec(ctx, `UPDATE accounts SET version=version+1,updated_at=$1 WHERE user_id=$2 AND id IN (SELECT account_id FROM transaction_postings WHERE transaction_id=$3 AND user_id=$2)`, now, userID, transactionID); err != nil {
		return err
	}
	_, err = s.tx.Exec(ctx, `INSERT INTO audit_logs (user_id,actor_user_id,action,resource_type,resource_id,metadata) VALUES ($1,$1,'transaction.void','transaction',$2,jsonb_build_object('reason',$3::text))`, userID, transactionID, reason)
	return err
}

func (s *PostgresStore) ClaimIdempotency(ctx context.Context, userID uuid.UUID, operation, key string, requestHash []byte, expiresAt time.Time) (*uuid.UUID, error) {
	command, err := s.database().Exec(ctx, `INSERT INTO idempotency_keys (user_id,operation,idempotency_key,request_hash,expires_at) VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, userID, operation, key, requestHash, expiresAt)
	if err != nil {
		return nil, err
	}
	if command.RowsAffected() == 1 {
		return nil, nil
	}
	var storedHash []byte
	var resourceID *uuid.UUID
	if err := s.database().QueryRow(ctx, `SELECT request_hash,resource_id FROM idempotency_keys WHERE user_id=$1 AND operation=$2 AND idempotency_key=$3`, userID, operation, key).Scan(&storedHash, &resourceID); err != nil {
		return nil, err
	}
	if !bytes.Equal(storedHash, requestHash) || resourceID == nil {
		return nil, ErrIdempotencyConflict
	}
	return resourceID, nil
}

func (s *PostgresStore) CompleteIdempotency(ctx context.Context, userID uuid.UUID, operation, key string, resourceID uuid.UUID) error {
	command, err := s.database().Exec(ctx, `UPDATE idempotency_keys SET resource_id=$1,response_status=201 WHERE user_id=$2 AND operation=$3 AND idempotency_key=$4 AND resource_id IS NULL`, resourceID, userID, operation, key)
	if err != nil {
		return err
	}
	if command.RowsAffected() != 1 {
		return ErrIdempotencyConflict
	}
	return nil
}

const transactionSelect = `
	SELECT t.id,t.user_id,t.primary_account_id,t.transaction_type,t.amount::text,t.currency_code,t.category_id,
	       t.transaction_date,t.posted_at,t.description,COALESCE(t.notes,''),COALESCE(t.reference,''),t.status,t.source,
	       t.original_transaction_id,t.transfer_group_id,t.created_at
	FROM transactions t`

type scanner interface{ Scan(...any) error }

func scanAccount(row scanner) (Account, error) {
	var account Account
	var opening, calculated string
	err := row.Scan(&account.ID, &account.UserID, &account.Name, &account.Type, &account.Side, &account.Currency,
		&opening, &calculated, &account.OpeningDate, &account.Institution, &account.MaskedIdentifier, &account.Notes, &account.Archived, &account.CreatedAt)
	if err != nil {
		return Account{}, err
	}
	account.OpeningBalance, err = decimal.NewFromString(opening)
	if err != nil {
		return Account{}, fmt.Errorf("parse opening balance: %w", err)
	}
	account.CalculatedBalance, err = decimal.NewFromString(calculated)
	return account, err
}

func scanTransaction(row scanner) (Transaction, error) {
	var transaction Transaction
	var amount string
	err := row.Scan(&transaction.ID, &transaction.UserID, &transaction.PrimaryAccountID, &transaction.Type, &amount, &transaction.Currency,
		&transaction.CategoryID, &transaction.TransactionDate, &transaction.PostedAt, &transaction.Description, &transaction.Notes,
		&transaction.Reference, &transaction.Status, &transaction.Source, &transaction.OriginalTransactionID, &transaction.TransferGroupID, &transaction.CreatedAt)
	if err != nil {
		return Transaction{}, err
	}
	transaction.Amount, err = decimal.NewFromString(amount)
	return transaction, err
}

func (s *PostgresStore) listSplits(ctx context.Context, userID, transactionID uuid.UUID) ([]Split, error) {
	rows, err := s.database().Query(ctx, `SELECT id,category_id,amount::text,COALESCE(notes,'') FROM transaction_splits WHERE user_id=$1 AND transaction_id=$2 ORDER BY id`, userID, transactionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var splits []Split
	for rows.Next() {
		var split Split
		var amount string
		if err := rows.Scan(&split.ID, &split.CategoryID, &amount, &split.Notes); err != nil {
			return nil, err
		}
		split.Amount, err = decimal.NewFromString(amount)
		if err != nil {
			return nil, err
		}
		splits = append(splits, split)
	}
	return splits, rows.Err()
}

func postingAccountIDs(postings []Posting) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(postings))
	ids := make([]uuid.UUID, 0, len(postings))
	for _, posting := range postings {
		if _, exists := seen[posting.AccountID]; !exists {
			seen[posting.AccountID] = struct{}{}
			ids = append(ids, posting.AccountID)
		}
	}
	return ids
}

func decimalString(value *decimal.Decimal) any {
	if value == nil {
		return nil
	}
	return value.String()
}
