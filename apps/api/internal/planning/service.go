package planning

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/srkcp/personal-finance/apps/api/internal/finance"
)

type Store interface {
	Owns(context.Context, uuid.UUID, Resource, uuid.UUID) (bool, error)
	CreateBudget(context.Context, Budget) error
	ListBudgets(context.Context, uuid.UUID) ([]Budget, error)
	CreateGoal(context.Context, Goal) error
	ListGoals(context.Context, uuid.UUID) ([]Goal, error)
	CreateGoalContribution(context.Context, GoalContribution) error
	CreateBill(context.Context, Bill) error
	ListBills(context.Context, uuid.UUID) ([]Bill, error)
	MarkBillPaid(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) error
	CreateSubscription(context.Context, Subscription) error
	ListSubscriptions(context.Context, uuid.UUID) ([]Subscription, error)
	CreateDebt(context.Context, Debt) error
	ListDebts(context.Context, uuid.UUID) ([]Debt, error)
	CreateDebtPayment(context.Context, DebtPayment) error
	CreateAsset(context.Context, Asset) error
	ListAssets(context.Context, uuid.UUID) ([]Asset, error)
}

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) Service { return Service{store: store, now: time.Now} }

type BudgetInput struct {
	CategoryID     string `json:"category_id"`
	Name           string `json:"name"`
	Amount         string `json:"budget_amount"`
	Currency       string `json:"currency_code"`
	PeriodType     string `json:"period_type"`
	StartDate      string `json:"start_date"`
	EndDate        string `json:"end_date"`
	RolloverMode   string `json:"rollover_mode"`
	AlertThreshold string `json:"alert_threshold"`
}

func (s Service) CreateBudget(ctx context.Context, userID uuid.UUID, in BudgetInput) (Budget, error) {
	in.Name = strings.TrimSpace(in.Name)
	if len(in.Name) < 1 || len(in.Name) > 120 {
		return Budget{}, errors.New("budget name is invalid")
	}
	if err := validMoney(in.Amount, in.Currency, true); err != nil {
		return Budget{}, err
	}
	if !oneOf(in.PeriodType, "weekly", "monthly", "annual", "custom") || !oneOf(in.RolloverMode, "none", "positive", "full") {
		return Budget{}, errors.New("budget period or rollover mode is invalid")
	}
	start, err := date(in.StartDate)
	if err != nil {
		return Budget{}, err
	}
	end, err := date(in.EndDate)
	if err != nil || end.Before(start) {
		return Budget{}, errors.New("budget date range is invalid")
	}
	threshold, err := decimal.NewFromString(in.AlertThreshold)
	if in.AlertThreshold == "" {
		threshold = decimal.NewFromInt(80)
		err = nil
	}
	if err != nil || threshold.IsNegative() {
		return Budget{}, errors.New("alert threshold is invalid")
	}
	item := Budget{ID: uuid.New(), UserID: userID, Name: in.Name, Amount: in.Amount, Currency: strings.ToUpper(in.Currency), PeriodType: in.PeriodType, StartDate: in.StartDate, EndDate: in.EndDate, RolloverMode: in.RolloverMode, AlertThreshold: threshold.String(), CreatedAt: s.now().UTC()}
	if in.CategoryID != "" {
		id, err := s.ownedID(ctx, userID, ResourceCategory, in.CategoryID)
		if err != nil {
			return Budget{}, err
		}
		item.CategoryID = &id
	}
	if err := s.store.CreateBudget(ctx, item); err != nil {
		return Budget{}, err
	}
	return item, nil
}
func (s Service) ListBudgets(ctx context.Context, userID uuid.UUID) ([]Budget, error) {
	return s.store.ListBudgets(ctx, userID)
}

type GoalInput struct {
	Name          string `json:"name"`
	Type          string `json:"goal_type"`
	TargetAmount  string `json:"target_amount"`
	OpeningAmount string `json:"opening_amount"`
	Currency      string `json:"currency_code"`
	TargetDate    string `json:"target_date"`
	Priority      int16  `json:"priority"`
}

func (s Service) CreateGoal(ctx context.Context, userID uuid.UUID, in GoalInput) (Goal, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 120 {
		return Goal{}, errors.New("goal name is invalid")
	}
	if strings.TrimSpace(in.Type) == "" {
		return Goal{}, errors.New("goal type is required")
	}
	if err := validMoney(in.TargetAmount, in.Currency, false); err != nil {
		return Goal{}, err
	}
	if in.OpeningAmount == "" {
		in.OpeningAmount = "0"
	}
	if err := validMoney(in.OpeningAmount, in.Currency, true); err != nil {
		return Goal{}, err
	}
	var targetDate *string
	if in.TargetDate != "" {
		if _, err := date(in.TargetDate); err != nil {
			return Goal{}, err
		}
		targetDate = &in.TargetDate
	}
	item := Goal{ID: uuid.New(), UserID: userID, Name: in.Name, Type: strings.TrimSpace(in.Type), TargetAmount: in.TargetAmount, CurrentAmount: in.OpeningAmount, Currency: strings.ToUpper(in.Currency), TargetDate: targetDate, Priority: in.Priority, Status: "active", CreatedAt: s.now().UTC()}
	if err := s.store.CreateGoal(ctx, item); err != nil {
		return Goal{}, err
	}
	return item, nil
}
func (s Service) ListGoals(ctx context.Context, userID uuid.UUID) ([]Goal, error) {
	return s.store.ListGoals(ctx, userID)
}

type ContributionInput struct {
	Amount        string `json:"amount"`
	Currency      string `json:"currency_code"`
	Date          string `json:"contribution_date"`
	TransactionID string `json:"transaction_id"`
	Notes         string `json:"notes"`
}

func (s Service) ContributeGoal(ctx context.Context, userID uuid.UUID, goalRaw string, in ContributionInput) (GoalContribution, error) {
	goalID, err := s.ownedID(ctx, userID, ResourceGoal, goalRaw)
	if err != nil {
		return GoalContribution{}, err
	}
	if err := validSignedMoney(in.Amount, in.Currency); err != nil {
		return GoalContribution{}, err
	}
	if _, err := date(in.Date); err != nil {
		return GoalContribution{}, err
	}
	item := GoalContribution{ID: uuid.New(), GoalID: goalID, UserID: userID, Amount: in.Amount, Currency: strings.ToUpper(in.Currency), Date: in.Date, Notes: strings.TrimSpace(in.Notes), CreatedAt: s.now().UTC()}
	if in.TransactionID != "" {
		id, err := s.ownedID(ctx, userID, ResourceTransaction, in.TransactionID)
		if err != nil {
			return GoalContribution{}, err
		}
		item.TransactionID = &id
	}
	if err := s.store.CreateGoalContribution(ctx, item); err != nil {
		return GoalContribution{}, err
	}
	return item, nil
}

type BillInput struct {
	Name       string `json:"name"`
	Amount     string `json:"amount"`
	Currency   string `json:"currency_code"`
	DueDate    string `json:"due_date"`
	AccountID  string `json:"account_id"`
	CategoryID string `json:"category_id"`
	Recurrence string `json:"recurrence"`
	Autopay    bool   `json:"autopay"`
}

func (s Service) CreateBill(ctx context.Context, userID uuid.UUID, in BillInput) (Bill, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 120 {
		return Bill{}, errors.New("bill name is invalid")
	}
	if err := validMoney(in.Amount, in.Currency, false); err != nil {
		return Bill{}, err
	}
	if _, err := date(in.DueDate); err != nil {
		return Bill{}, err
	}
	item := Bill{ID: uuid.New(), UserID: userID, Name: in.Name, Amount: in.Amount, Currency: strings.ToUpper(in.Currency), DueDate: in.DueDate, Recurrence: strings.TrimSpace(in.Recurrence), Autopay: in.Autopay, Status: "upcoming", CreatedAt: s.now().UTC()}
	if in.AccountID != "" {
		id, err := s.ownedID(ctx, userID, ResourceAccount, in.AccountID)
		if err != nil {
			return Bill{}, err
		}
		item.AccountID = &id
	}
	if in.CategoryID != "" {
		id, err := s.ownedID(ctx, userID, ResourceCategory, in.CategoryID)
		if err != nil {
			return Bill{}, err
		}
		item.CategoryID = &id
	}
	if err := s.store.CreateBill(ctx, item); err != nil {
		return Bill{}, err
	}
	return item, nil
}
func (s Service) ListBills(ctx context.Context, userID uuid.UUID) ([]Bill, error) {
	return s.store.ListBills(ctx, userID)
}
func (s Service) MarkBillPaid(ctx context.Context, userID uuid.UUID, billRaw, transactionRaw string) error {
	billID, err := uuid.Parse(billRaw)
	if err != nil {
		return ErrNotFound
	}
	transactionID, err := s.ownedID(ctx, userID, ResourceTransaction, transactionRaw)
	if err != nil {
		return err
	}
	return s.store.MarkBillPaid(ctx, userID, billID, transactionID, s.now().UTC())
}

type SubscriptionInput struct {
	Provider         string `json:"provider"`
	Plan             string `json:"plan"`
	Amount           string `json:"amount"`
	Currency         string `json:"currency_code"`
	BillingCycle     string `json:"billing_cycle"`
	NextBillingDate  string `json:"next_billing_date"`
	PaymentAccountID string `json:"payment_account_id"`
	CategoryID       string `json:"category_id"`
	Status           string `json:"status"`
}

func (s Service) CreateSubscription(ctx context.Context, userID uuid.UUID, in SubscriptionInput) (Subscription, error) {
	in.Provider = strings.TrimSpace(in.Provider)
	if in.Provider == "" || len(in.Provider) > 120 {
		return Subscription{}, errors.New("subscription provider is invalid")
	}
	if err := validMoney(in.Amount, in.Currency, true); err != nil {
		return Subscription{}, err
	}
	if strings.TrimSpace(in.BillingCycle) == "" {
		return Subscription{}, errors.New("billing cycle is required")
	}
	if in.Status == "" {
		in.Status = "active"
	}
	if !oneOf(in.Status, "active", "paused", "cancelled", "trial") {
		return Subscription{}, errors.New("subscription status is invalid")
	}
	item := Subscription{ID: uuid.New(), UserID: userID, Provider: in.Provider, Plan: strings.TrimSpace(in.Plan), Amount: in.Amount, Currency: strings.ToUpper(in.Currency), BillingCycle: strings.TrimSpace(in.BillingCycle), Status: in.Status, CreatedAt: s.now().UTC()}
	if in.NextBillingDate != "" {
		if _, err := date(in.NextBillingDate); err != nil {
			return Subscription{}, err
		}
		item.NextBillingDate = &in.NextBillingDate
	}
	if in.PaymentAccountID != "" {
		id, err := s.ownedID(ctx, userID, ResourceAccount, in.PaymentAccountID)
		if err != nil {
			return Subscription{}, err
		}
		item.PaymentAccountID = &id
	}
	if in.CategoryID != "" {
		id, err := s.ownedID(ctx, userID, ResourceCategory, in.CategoryID)
		if err != nil {
			return Subscription{}, err
		}
		item.CategoryID = &id
	}
	if err := s.store.CreateSubscription(ctx, item); err != nil {
		return Subscription{}, err
	}
	return item, nil
}
func (s Service) ListSubscriptions(ctx context.Context, userID uuid.UUID) ([]Subscription, error) {
	return s.store.ListSubscriptions(ctx, userID)
}

type DebtInput struct {
	AccountID         string `json:"account_id"`
	Name              string `json:"name"`
	Type              string `json:"debt_type"`
	OriginalPrincipal string `json:"original_principal"`
	Currency          string `json:"currency_code"`
	InterestRate      string `json:"interest_rate"`
	PaymentAmount     string `json:"payment_amount"`
	PaymentFrequency  string `json:"payment_frequency"`
	StartDate         string `json:"start_date"`
	ExpectedEndDate   string `json:"expected_end_date"`
}

func (s Service) CreateDebt(ctx context.Context, userID uuid.UUID, in DebtInput) (Debt, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || strings.TrimSpace(in.Type) == "" {
		return Debt{}, errors.New("debt name and type are required")
	}
	if err := validMoney(in.OriginalPrincipal, in.Currency, true); err != nil {
		return Debt{}, err
	}
	item := Debt{ID: uuid.New(), UserID: userID, Name: in.Name, Type: strings.TrimSpace(in.Type), OriginalPrincipal: in.OriginalPrincipal, RemainingBalance: in.OriginalPrincipal, Currency: strings.ToUpper(in.Currency), PaymentFrequency: strings.TrimSpace(in.PaymentFrequency), Status: "active", CreatedAt: s.now().UTC()}
	if in.AccountID != "" {
		id, err := s.ownedID(ctx, userID, ResourceAccount, in.AccountID)
		if err != nil {
			return Debt{}, err
		}
		item.AccountID = &id
	}
	if in.InterestRate != "" {
		rate, err := decimal.NewFromString(in.InterestRate)
		if err != nil || rate.IsNegative() {
			return Debt{}, errors.New("interest rate is invalid")
		}
		formatted := rate.String()
		item.InterestRate = &formatted
	}
	if in.PaymentAmount != "" {
		if err := validMoney(in.PaymentAmount, in.Currency, false); err != nil {
			return Debt{}, err
		}
		item.PaymentAmount = &in.PaymentAmount
	}
	if in.StartDate != "" {
		if _, err := date(in.StartDate); err != nil {
			return Debt{}, err
		}
		item.StartDate = &in.StartDate
	}
	if in.ExpectedEndDate != "" {
		if _, err := date(in.ExpectedEndDate); err != nil {
			return Debt{}, err
		}
		item.ExpectedEndDate = &in.ExpectedEndDate
	}
	if err := s.store.CreateDebt(ctx, item); err != nil {
		return Debt{}, err
	}
	return item, nil
}
func (s Service) ListDebts(ctx context.Context, userID uuid.UUID) ([]Debt, error) {
	return s.store.ListDebts(ctx, userID)
}

type DebtPaymentInput struct {
	TransactionID   string `json:"transaction_id"`
	TotalAmount     string `json:"total_amount"`
	PrincipalAmount string `json:"principal_amount"`
	InterestAmount  string `json:"interest_amount"`
	FeeAmount       string `json:"fee_amount"`
	PaymentDate     string `json:"payment_date"`
	AllocationKnown bool   `json:"allocation_known"`
	Currency        string `json:"currency_code"`
}

func (s Service) PayDebt(ctx context.Context, userID uuid.UUID, debtRaw string, in DebtPaymentInput) (DebtPayment, error) {
	debtID, err := s.ownedID(ctx, userID, ResourceDebt, debtRaw)
	if err != nil {
		return DebtPayment{}, err
	}
	if err := validMoney(in.TotalAmount, in.Currency, false); err != nil {
		return DebtPayment{}, err
	}
	if _, err := date(in.PaymentDate); err != nil {
		return DebtPayment{}, err
	}
	item := DebtPayment{ID: uuid.New(), DebtID: debtID, UserID: userID, TotalAmount: in.TotalAmount, PaymentDate: in.PaymentDate, AllocationKnown: in.AllocationKnown, CreatedAt: s.now().UTC()}
	if in.TransactionID != "" {
		id, err := s.ownedID(ctx, userID, ResourceTransaction, in.TransactionID)
		if err != nil {
			return DebtPayment{}, err
		}
		item.TransactionID = &id
	}
	if in.AllocationKnown {
		values := []string{in.PrincipalAmount, in.InterestAmount, in.FeeAmount}
		sum := decimal.Zero
		refs := []**string{&item.PrincipalAmount, &item.InterestAmount, &item.FeeAmount}
		for i, raw := range values {
			if raw == "" {
				raw = "0"
			}
			if err := validMoney(raw, in.Currency, true); err != nil {
				return DebtPayment{}, err
			}
			v, _ := decimal.NewFromString(raw)
			sum = sum.Add(v)
			formatted := v.String()
			*refs[i] = &formatted
		}
		total, _ := decimal.NewFromString(in.TotalAmount)
		if !sum.Equal(total) {
			return DebtPayment{}, errors.New("debt payment allocation must equal total")
		}
	}
	if err := s.store.CreateDebtPayment(ctx, item); err != nil {
		return DebtPayment{}, err
	}
	return item, nil
}

type AssetInput struct {
	Name                  string `json:"name"`
	Category              string `json:"category"`
	PurchaseValue         string `json:"purchase_value"`
	CurrentEstimatedValue string `json:"current_estimated_value"`
	Currency              string `json:"currency_code"`
	ValuationDate         string `json:"valuation_date"`
	Notes                 string `json:"notes"`
}

func (s Service) CreateAsset(ctx context.Context, userID uuid.UUID, in AssetInput) (Asset, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || strings.TrimSpace(in.Category) == "" {
		return Asset{}, errors.New("asset name and category are required")
	}
	if err := validMoney(in.CurrentEstimatedValue, in.Currency, true); err != nil {
		return Asset{}, err
	}
	if _, err := date(in.ValuationDate); err != nil {
		return Asset{}, err
	}
	item := Asset{ID: uuid.New(), UserID: userID, Name: in.Name, Category: strings.TrimSpace(in.Category), CurrentEstimatedValue: in.CurrentEstimatedValue, Currency: strings.ToUpper(in.Currency), ValuationDate: in.ValuationDate, ValuationSource: "manual", Notes: strings.TrimSpace(in.Notes), CreatedAt: s.now().UTC()}
	if in.PurchaseValue != "" {
		if err := validMoney(in.PurchaseValue, in.Currency, true); err != nil {
			return Asset{}, err
		}
		item.PurchaseValue = &in.PurchaseValue
	}
	if err := s.store.CreateAsset(ctx, item); err != nil {
		return Asset{}, err
	}
	return item, nil
}
func (s Service) ListAssets(ctx context.Context, userID uuid.UUID) ([]Asset, error) {
	return s.store.ListAssets(ctx, userID)
}

func (s Service) ownedID(ctx context.Context, userID uuid.UUID, resource Resource, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, ErrNotFound
	}
	owned, err := s.store.Owns(ctx, userID, resource, id)
	if err != nil {
		return uuid.Nil, err
	}
	if !owned {
		return uuid.Nil, ErrNotFound
	}
	return id, nil
}
func date(raw string) (time.Time, error) {
	value, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, errors.New("date must use YYYY-MM-DD")
	}
	return value, nil
}
func oneOf(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
func validMoney(raw, currency string, allowZero bool) error {
	value, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || value.IsNegative() || (!allowZero && value.IsZero()) {
		return finance.ErrInvalidAmount
	}
	if value.IsZero() {
		_, err = finance.ParseMoney("1", currency, false)
		return err
	}
	_, err = finance.ParseMoney(raw, currency, false)
	return err
}
func validSignedMoney(raw, currency string) error {
	value, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || value.IsZero() {
		return finance.ErrInvalidAmount
	}
	_, err = finance.ParseMoney(value.Abs().String(), currency, false)
	return err
}
