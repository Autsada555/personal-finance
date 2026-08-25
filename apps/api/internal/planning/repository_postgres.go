package planning

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct{ pool *pgxpool.Pool }

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore { return &PostgresStore{pool: pool} }

func (s *PostgresStore) Owns(ctx context.Context, userID uuid.UUID, resource Resource, id uuid.UUID) (bool, error) {
	queries := map[Resource]string{
		ResourceAccount: "SELECT EXISTS(SELECT 1 FROM accounts WHERE user_id=$1 AND id=$2)", ResourceCategory: "SELECT EXISTS(SELECT 1 FROM categories WHERE user_id=$1 AND id=$2)",
		ResourceTransaction: "SELECT EXISTS(SELECT 1 FROM transactions WHERE user_id=$1 AND id=$2)", ResourceGoal: "SELECT EXISTS(SELECT 1 FROM goals WHERE user_id=$1 AND id=$2)", ResourceDebt: "SELECT EXISTS(SELECT 1 FROM debts WHERE user_id=$1 AND id=$2)",
	}
	query, ok := queries[resource]
	if !ok {
		return false, errors.New("unsupported ownership resource")
	}
	var exists bool
	err := s.pool.QueryRow(ctx, query, userID, id).Scan(&exists)
	return exists, err
}

func (s *PostgresStore) CreateBudget(ctx context.Context, v Budget) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO budgets(id,user_id,category_id,name,budget_amount,currency_code,period_type,start_date,end_date,rollover_mode,alert_threshold,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$12)`, v.ID, v.UserID, v.CategoryID, v.Name, v.Amount, v.Currency, v.PeriodType, v.StartDate, v.EndDate, v.RolloverMode, v.AlertThreshold, v.CreatedAt)
	return err
}
func (s *PostgresStore) ListBudgets(ctx context.Context, userID uuid.UUID) ([]Budget, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,category_id,name,budget_amount::text,currency_code,period_type,start_date::text,end_date::text,rollover_mode,alert_threshold::text,is_archived,created_at FROM budgets WHERE user_id=$1 AND NOT is_archived ORDER BY start_date DESC,id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Budget{}
	for rows.Next() {
		var v Budget
		if err := rows.Scan(&v.ID, &v.UserID, &v.CategoryID, &v.Name, &v.Amount, &v.Currency, &v.PeriodType, &v.StartDate, &v.EndDate, &v.RolloverMode, &v.AlertThreshold, &v.Archived, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *PostgresStore) CreateGoal(ctx context.Context, v Goal) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO goals(id,user_id,name,goal_type,target_amount,opening_amount,currency_code,target_date,priority,status,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$11)`, v.ID, v.UserID, v.Name, v.Type, v.TargetAmount, v.CurrentAmount, v.Currency, v.TargetDate, v.Priority, v.Status, v.CreatedAt)
	return err
}
func (s *PostgresStore) ListGoals(ctx context.Context, userID uuid.UUID) ([]Goal, error) {
	rows, err := s.pool.Query(ctx, `SELECT g.id,g.user_id,g.name,g.goal_type,g.target_amount::text,(g.opening_amount+COALESCE(sum(c.amount),0))::text,g.currency_code,g.target_date::text,g.priority,g.status,g.created_at FROM goals g LEFT JOIN goal_contributions c ON c.goal_id=g.id AND c.user_id=g.user_id WHERE g.user_id=$1 GROUP BY g.id ORDER BY g.priority DESC,g.created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Goal{}
	for rows.Next() {
		var v Goal
		if err := rows.Scan(&v.ID, &v.UserID, &v.Name, &v.Type, &v.TargetAmount, &v.CurrentAmount, &v.Currency, &v.TargetDate, &v.Priority, &v.Status, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *PostgresStore) CreateGoalContribution(ctx context.Context, v GoalContribution) error {
	tag, err := s.pool.Exec(ctx, `INSERT INTO goal_contributions(id,goal_id,user_id,transaction_id,amount,currency_code,contribution_date,notes,created_at) SELECT $1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9 WHERE EXISTS(SELECT 1 FROM goals WHERE id=$2 AND user_id=$3 AND currency_code=$6)`, v.ID, v.GoalID, v.UserID, v.TransactionID, v.Amount, v.Currency, v.Date, v.Notes, v.CreatedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) CreateBill(ctx context.Context, v Bill) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO bills(id,user_id,name,amount,currency_code,due_date,account_id,category_id,recurrence,autopay,status,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),$10,$11,$12,$12)`, v.ID, v.UserID, v.Name, v.Amount, v.Currency, v.DueDate, v.AccountID, v.CategoryID, v.Recurrence, v.Autopay, v.Status, v.CreatedAt)
	return err
}
func (s *PostgresStore) ListBills(ctx context.Context, userID uuid.UUID) ([]Bill, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,name,amount::text,currency_code,due_date::text,account_id,category_id,COALESCE(recurrence,''),autopay,CASE WHEN status IN('upcoming','due') AND due_date<current_date THEN 'overdue' ELSE status END,paid_transaction_id,created_at FROM bills WHERE user_id=$1 ORDER BY due_date,id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bill{}
	for rows.Next() {
		var v Bill
		if err := rows.Scan(&v.ID, &v.UserID, &v.Name, &v.Amount, &v.Currency, &v.DueDate, &v.AccountID, &v.CategoryID, &v.Recurrence, &v.Autopay, &v.Status, &v.PaidTransactionID, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *PostgresStore) MarkBillPaid(ctx context.Context, userID, billID, transactionID uuid.UUID, now time.Time) error {
	tag, err := s.pool.Exec(ctx, `UPDATE bills b SET status='paid',paid_transaction_id=$1,updated_at=$2 WHERE b.user_id=$3 AND b.id=$4 AND b.status<>'paid' AND EXISTS(SELECT 1 FROM transactions t WHERE t.id=$1 AND t.user_id=$3 AND t.status='posted' AND t.transaction_type='expense' AND t.amount=b.amount AND t.currency_code=b.currency_code AND (b.account_id IS NULL OR b.account_id=t.primary_account_id))`, transactionID, now, userID, billID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}

func (s *PostgresStore) CreateSubscription(ctx context.Context, v Subscription) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO subscriptions(id,user_id,provider,plan,amount,currency_code,billing_cycle,next_billing_date,payment_account_id,category_id,status,created_at,updated_at) VALUES($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10,$11,$12,$12)`, v.ID, v.UserID, v.Provider, v.Plan, v.Amount, v.Currency, v.BillingCycle, v.NextBillingDate, v.PaymentAccountID, v.CategoryID, v.Status, v.CreatedAt)
	return err
}
func (s *PostgresStore) ListSubscriptions(ctx context.Context, userID uuid.UUID) ([]Subscription, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,provider,COALESCE(plan,''),amount::text,currency_code,billing_cycle,next_billing_date::text,payment_account_id,category_id,status,created_at FROM subscriptions WHERE user_id=$1 ORDER BY next_billing_date NULLS LAST,id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Subscription{}
	for rows.Next() {
		var v Subscription
		if err := rows.Scan(&v.ID, &v.UserID, &v.Provider, &v.Plan, &v.Amount, &v.Currency, &v.BillingCycle, &v.NextBillingDate, &v.PaymentAccountID, &v.CategoryID, &v.Status, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *PostgresStore) CreateDebt(ctx context.Context, v Debt) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO debts(id,user_id,account_id,name,debt_type,original_principal,currency_code,interest_rate,payment_amount,payment_frequency,start_date,expected_end_date,status,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''),$11,$12,$13,$14,$14)`, v.ID, v.UserID, v.AccountID, v.Name, v.Type, v.OriginalPrincipal, v.Currency, v.InterestRate, v.PaymentAmount, v.PaymentFrequency, v.StartDate, v.ExpectedEndDate, v.Status, v.CreatedAt)
	return err
}
func (s *PostgresStore) ListDebts(ctx context.Context, userID uuid.UUID) ([]Debt, error) {
	rows, err := s.pool.Query(ctx, `SELECT d.id,d.user_id,d.account_id,d.name,d.debt_type,d.original_principal::text,GREATEST(d.original_principal-COALESCE(sum(p.principal_amount) FILTER(WHERE p.allocation_known),0),0)::text,d.currency_code,d.interest_rate::text,d.payment_amount::text,COALESCE(d.payment_frequency,''),d.start_date::text,d.expected_end_date::text,d.status,d.created_at FROM debts d LEFT JOIN debt_payments p ON p.debt_id=d.id AND p.user_id=d.user_id WHERE d.user_id=$1 GROUP BY d.id ORDER BY d.created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Debt{}
	for rows.Next() {
		var v Debt
		if err := rows.Scan(&v.ID, &v.UserID, &v.AccountID, &v.Name, &v.Type, &v.OriginalPrincipal, &v.RemainingBalance, &v.Currency, &v.InterestRate, &v.PaymentAmount, &v.PaymentFrequency, &v.StartDate, &v.ExpectedEndDate, &v.Status, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *PostgresStore) CreateDebtPayment(ctx context.Context, v DebtPayment) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO debt_payments(id,debt_id,user_id,transaction_id,total_amount,principal_amount,interest_amount,fee_amount,payment_date,allocation_known,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, v.ID, v.DebtID, v.UserID, v.TransactionID, v.TotalAmount, v.PrincipalAmount, v.InterestAmount, v.FeeAmount, v.PaymentDate, v.AllocationKnown, v.CreatedAt)
	return err
}

func (s *PostgresStore) CreateAsset(ctx context.Context, v Asset) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO assets(id,user_id,name,category,purchase_value,current_estimated_value,currency_code,valuation_date,valuation_source,notes,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''),$11,$11)`, v.ID, v.UserID, v.Name, v.Category, v.PurchaseValue, v.CurrentEstimatedValue, v.Currency, v.ValuationDate, v.ValuationSource, v.Notes, v.CreatedAt)
	return err
}
func (s *PostgresStore) ListAssets(ctx context.Context, userID uuid.UUID) ([]Asset, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,user_id,name,category,purchase_value::text,current_estimated_value::text,currency_code,valuation_date::text,valuation_source,COALESCE(notes,''),is_archived,created_at FROM assets WHERE user_id=$1 AND NOT is_archived ORDER BY name,id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Asset{}
	for rows.Next() {
		var v Asset
		if err := rows.Scan(&v.ID, &v.UserID, &v.Name, &v.Category, &v.PurchaseValue, &v.CurrentEstimatedValue, &v.Currency, &v.ValuationDate, &v.ValuationSource, &v.Notes, &v.Archived, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
