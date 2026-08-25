package portfolio

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct{ pool *pgxpool.Pool }

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }
func (s *PostgresStore) OwnsInvestmentAccount(ctx context.Context, userID, accountID uuid.UUID) (bool, error) {
	var value bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM accounts WHERE user_id=$1 AND id=$2 AND account_type='investment' AND NOT is_archived)`, userID, accountID).Scan(&value)
	return value, err
}
func (s *PostgresStore) CreateSecurity(ctx context.Context, v Security) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO securities(id,user_id,symbol,name,asset_type,currency_code,created_at) VALUES($1,$2,$3,$4,$5,$6,$7)`, v.ID, v.UserID, v.Symbol, v.Name, v.AssetType, v.Currency, v.CreatedAt)
	return err
}
func (s *PostgresStore) GetSecurity(ctx context.Context, userID, securityID uuid.UUID) (Security, error) {
	var v Security
	err := s.pool.QueryRow(ctx, `SELECT id,user_id,symbol,name,asset_type,currency_code,created_at FROM securities WHERE user_id=$1 AND id=$2`, userID, securityID).Scan(&v.ID, &v.UserID, &v.Symbol, &v.Name, &v.AssetType, &v.Currency, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Security{}, ErrNotFound
	}
	return v, err
}
func (s *PostgresStore) ListSecurities(ctx context.Context, userID uuid.UUID) ([]Security, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,symbol,name,asset_type,currency_code,created_at FROM securities WHERE user_id=$1 ORDER BY symbol,currency_code,id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Security{}
	for rows.Next() {
		var v Security
		if err := rows.Scan(&v.ID, &v.UserID, &v.Symbol, &v.Name, &v.AssetType, &v.Currency, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *PostgresStore) CreateEvent(ctx context.Context, v Event) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO investment_transactions(id,user_id,account_id,security_id,event_type,quantity,unit_price,gross_amount,fees,tax_withheld,currency_code,transaction_date,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, v.ID, v.UserID, v.AccountID, v.SecurityID, v.Type, v.Quantity, v.UnitPrice, v.GrossAmount, v.Fees, v.TaxWithheld, v.Currency, v.Date, v.CreatedAt)
	return err
}
func (s *PostgresStore) ListEvents(ctx context.Context, userID uuid.UUID, securityID *uuid.UUID) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,account_id,security_id,event_type,quantity::text,unit_price::text,gross_amount::text,fees::text,tax_withheld::text,currency_code,transaction_date::text,created_at FROM investment_transactions WHERE user_id=$1 AND ($2::uuid IS NULL OR security_id=$2) ORDER BY transaction_date,id`, userID, securityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var v Event
		if err := rows.Scan(&v.ID, &v.UserID, &v.AccountID, &v.SecurityID, &v.Type, &v.Quantity, &v.UnitPrice, &v.GrossAmount, &v.Fees, &v.TaxWithheld, &v.Currency, &v.Date, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *PostgresStore) ListAccountSecurityEvents(ctx context.Context, userID, accountID, securityID uuid.UUID) ([]Event, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,account_id,security_id,event_type,quantity::text,unit_price::text,gross_amount::text,fees::text,tax_withheld::text,currency_code,transaction_date::text,created_at FROM investment_transactions WHERE user_id=$1 AND account_id=$2 AND security_id=$3 ORDER BY transaction_date,id`, userID, accountID, securityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var v Event
		if err := rows.Scan(&v.ID, &v.UserID, &v.AccountID, &v.SecurityID, &v.Type, &v.Quantity, &v.UnitPrice, &v.GrossAmount, &v.Fees, &v.TaxWithheld, &v.Currency, &v.Date, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *PostgresStore) UpsertPrice(ctx context.Context, v Price) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO security_prices(id,security_id,user_id,price,currency_code,price_at,source) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(security_id,user_id,price_at,source) DO UPDATE SET price=EXCLUDED.price,currency_code=EXCLUDED.currency_code`, v.ID, v.SecurityID, v.UserID, v.Price, v.Currency, v.PriceAt, v.Source)
	return err
}
func (s *PostgresStore) LatestPrices(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]Price, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON(security_id) id,security_id,user_id,price::text,currency_code,price_at,source FROM security_prices WHERE user_id=$1 ORDER BY security_id,price_at DESC,id DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]Price{}
	for rows.Next() {
		var v Price
		if err := rows.Scan(&v.ID, &v.SecurityID, &v.UserID, &v.Price, &v.Currency, &v.PriceAt, &v.Source); err != nil {
			return nil, err
		}
		out[v.SecurityID] = v
	}
	return out, rows.Err()
}
