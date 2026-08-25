package reports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type PostgresStore struct{ pool *pgxpool.Pool }

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

func (s *PostgresStore) AccountTotals(ctx context.Context, userID uuid.UUID, asOf time.Time) ([]AccountTotals, error) {
	rows, err := s.pool.Query(ctx, `
		WITH balances AS (
			SELECT a.currency_code,a.balance_side,a.account_type,
			       a.opening_balance + COALESCE(sum(p.natural_effect) FILTER (WHERE t.status='posted' AND t.transaction_date <= $2::date),0) AS balance
			FROM accounts a
			LEFT JOIN transaction_postings p ON p.account_id=a.id AND p.user_id=a.user_id
			LEFT JOIN transactions t ON t.id=p.transaction_id AND t.user_id=a.user_id
			WHERE a.user_id=$1
			GROUP BY a.id
		)
		SELECT currency_code,
		       COALESCE(sum(balance) FILTER (WHERE balance_side='asset'),0)::text,
		       COALESCE(sum(balance) FILTER (WHERE balance_side='liability'),0)::text,
		       COALESCE(sum(balance) FILTER (WHERE balance_side='asset' AND account_type IN ('cash','bank','savings','current','digital_wallet')),0)::text
		FROM balances GROUP BY currency_code ORDER BY currency_code`, userID, asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []AccountTotals{}
	for rows.Next() {
		var item AccountTotals
		var assets, liabilities, cash string
		if err := rows.Scan(&item.Currency, &assets, &liabilities, &cash); err != nil {
			return nil, err
		}
		item.Assets, err = decimal.NewFromString(assets)
		if err != nil {
			return nil, err
		}
		item.Liabilities, err = decimal.NewFromString(liabilities)
		if err != nil {
			return nil, err
		}
		item.CashAvailable, err = decimal.NewFromString(cash)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *PostgresStore) FlowTotals(ctx context.Context, userID uuid.UUID, start, end time.Time) ([]FlowTotals, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT currency_code,
		       COALESCE(sum(amount) FILTER (WHERE transaction_type='income'),0)::text,
		       COALESCE(sum(amount) FILTER (WHERE transaction_type='expense'),0)::text,
		       COALESCE(sum(amount) FILTER (WHERE transaction_type='refund'),0)::text
		FROM transactions
		WHERE user_id=$1 AND status='posted' AND transaction_date >= $2::date AND transaction_date < $3::date
		GROUP BY currency_code ORDER BY currency_code`, userID, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []FlowTotals{}
	for rows.Next() {
		var item FlowTotals
		var income, expenses, refunds string
		if err := rows.Scan(&item.Currency, &income, &expenses, &refunds); err != nil {
			return nil, err
		}
		item.Income, err = decimal.NewFromString(income)
		if err != nil {
			return nil, err
		}
		item.GrossExpense, err = decimal.NewFromString(expenses)
		if err != nil {
			return nil, err
		}
		item.Refunds, err = decimal.NewFromString(refunds)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}
