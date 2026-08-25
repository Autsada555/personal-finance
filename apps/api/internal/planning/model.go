package planning

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var ErrNotFound = errors.New("planning record not found")

type Budget struct {
	ID             uuid.UUID  `json:"id"`
	UserID         uuid.UUID  `json:"-"`
	CategoryID     *uuid.UUID `json:"category_id,omitempty"`
	Name           string     `json:"name"`
	Amount         string     `json:"budget_amount"`
	Currency       string     `json:"currency_code"`
	PeriodType     string     `json:"period_type"`
	StartDate      string     `json:"start_date"`
	EndDate        string     `json:"end_date"`
	RolloverMode   string     `json:"rollover_mode"`
	AlertThreshold string     `json:"alert_threshold"`
	Archived       bool       `json:"is_archived"`
	CreatedAt      time.Time  `json:"created_at"`
}

type Goal struct {
	ID            uuid.UUID `json:"id"`
	UserID        uuid.UUID `json:"-"`
	Name          string    `json:"name"`
	Type          string    `json:"goal_type"`
	TargetAmount  string    `json:"target_amount"`
	CurrentAmount string    `json:"current_amount"`
	Currency      string    `json:"currency_code"`
	TargetDate    *string   `json:"target_date,omitempty"`
	Priority      int16     `json:"priority"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
}

type GoalContribution struct {
	ID            uuid.UUID  `json:"id"`
	GoalID        uuid.UUID  `json:"goal_id"`
	UserID        uuid.UUID  `json:"-"`
	TransactionID *uuid.UUID `json:"transaction_id,omitempty"`
	Amount        string     `json:"amount"`
	Currency      string     `json:"currency_code"`
	Date          string     `json:"contribution_date"`
	Notes         string     `json:"notes,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

type Bill struct {
	ID                uuid.UUID  `json:"id"`
	UserID            uuid.UUID  `json:"-"`
	Name              string     `json:"name"`
	Amount            string     `json:"amount"`
	Currency          string     `json:"currency_code"`
	DueDate           string     `json:"due_date"`
	AccountID         *uuid.UUID `json:"account_id,omitempty"`
	CategoryID        *uuid.UUID `json:"category_id,omitempty"`
	Recurrence        string     `json:"recurrence,omitempty"`
	Autopay           bool       `json:"autopay"`
	Status            string     `json:"status"`
	PaidTransactionID *uuid.UUID `json:"paid_transaction_id,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
}

type Subscription struct {
	ID               uuid.UUID  `json:"id"`
	UserID           uuid.UUID  `json:"-"`
	Provider         string     `json:"provider"`
	Plan             string     `json:"plan,omitempty"`
	Amount           string     `json:"amount"`
	Currency         string     `json:"currency_code"`
	BillingCycle     string     `json:"billing_cycle"`
	NextBillingDate  *string    `json:"next_billing_date,omitempty"`
	PaymentAccountID *uuid.UUID `json:"payment_account_id,omitempty"`
	CategoryID       *uuid.UUID `json:"category_id,omitempty"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
}

type Debt struct {
	ID                uuid.UUID  `json:"id"`
	UserID            uuid.UUID  `json:"-"`
	AccountID         *uuid.UUID `json:"account_id,omitempty"`
	Name              string     `json:"name"`
	Type              string     `json:"debt_type"`
	OriginalPrincipal string     `json:"original_principal"`
	RemainingBalance  string     `json:"remaining_balance"`
	Currency          string     `json:"currency_code"`
	InterestRate      *string    `json:"interest_rate,omitempty"`
	PaymentAmount     *string    `json:"payment_amount,omitempty"`
	PaymentFrequency  string     `json:"payment_frequency,omitempty"`
	StartDate         *string    `json:"start_date,omitempty"`
	ExpectedEndDate   *string    `json:"expected_end_date,omitempty"`
	Status            string     `json:"status"`
	CreatedAt         time.Time  `json:"created_at"`
}

type DebtPayment struct {
	ID              uuid.UUID  `json:"id"`
	DebtID          uuid.UUID  `json:"debt_id"`
	UserID          uuid.UUID  `json:"-"`
	TransactionID   *uuid.UUID `json:"transaction_id,omitempty"`
	TotalAmount     string     `json:"total_amount"`
	PrincipalAmount *string    `json:"principal_amount,omitempty"`
	InterestAmount  *string    `json:"interest_amount,omitempty"`
	FeeAmount       *string    `json:"fee_amount,omitempty"`
	PaymentDate     string     `json:"payment_date"`
	AllocationKnown bool       `json:"allocation_known"`
	CreatedAt       time.Time  `json:"created_at"`
}

type Asset struct {
	ID                    uuid.UUID `json:"id"`
	UserID                uuid.UUID `json:"-"`
	Name                  string    `json:"name"`
	Category              string    `json:"category"`
	PurchaseValue         *string   `json:"purchase_value,omitempty"`
	CurrentEstimatedValue string    `json:"current_estimated_value"`
	Currency              string    `json:"currency_code"`
	ValuationDate         string    `json:"valuation_date"`
	ValuationSource       string    `json:"valuation_source"`
	Notes                 string    `json:"notes,omitempty"`
	Archived              bool      `json:"is_archived"`
	CreatedAt             time.Time `json:"created_at"`
}

type Resource string

const (
	ResourceAccount     Resource = "account"
	ResourceCategory    Resource = "category"
	ResourceTransaction Resource = "transaction"
	ResourceGoal        Resource = "goal"
	ResourceDebt        Resource = "debt"
)
