package ledger

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/srkcp/personal-finance/apps/api/internal/finance"
)

var (
	ErrNotFound            = errors.New("financial record not found")
	ErrArchivedAccount     = errors.New("account is archived")
	ErrIdempotencyConflict = errors.New("idempotency key was reused with different input")
)

type Account struct {
	ID                    uuid.UUID           `json:"id"`
	UserID                uuid.UUID           `json:"-"`
	Name                  string              `json:"name"`
	Type                  string              `json:"type"`
	Side                  finance.AccountSide `json:"balance_side"`
	Currency              string              `json:"currency_code"`
	OpeningBalance        decimal.Decimal     `json:"-"`
	OpeningBalanceText    string              `json:"opening_balance"`
	CalculatedBalance     decimal.Decimal     `json:"-"`
	CalculatedBalanceText string              `json:"calculated_balance"`
	OpeningDate           time.Time           `json:"opening_date"`
	Institution           string              `json:"institution,omitempty"`
	MaskedIdentifier      string              `json:"account_identifier_masked,omitempty"`
	Notes                 string              `json:"notes,omitempty"`
	Archived              bool                `json:"is_archived"`
	CreatedAt             time.Time           `json:"created_at"`
}

func (a *Account) prepareJSON() {
	a.OpeningBalanceText = a.OpeningBalance.StringFixed(currencyScale(a.Currency))
	a.CalculatedBalanceText = a.CalculatedBalance.StringFixed(currencyScale(a.Currency))
}

type Transaction struct {
	ID                    uuid.UUID       `json:"id"`
	UserID                uuid.UUID       `json:"-"`
	PrimaryAccountID      uuid.UUID       `json:"account_id"`
	Type                  string          `json:"type"`
	Amount                decimal.Decimal `json:"-"`
	AmountText            string          `json:"amount"`
	Currency              string          `json:"currency_code"`
	CategoryID            *uuid.UUID      `json:"category_id,omitempty"`
	TransactionDate       time.Time       `json:"transaction_date"`
	PostedAt              *time.Time      `json:"posted_at,omitempty"`
	Description           string          `json:"description"`
	Notes                 string          `json:"notes,omitempty"`
	Reference             string          `json:"reference,omitempty"`
	Status                string          `json:"status"`
	Source                string          `json:"source"`
	OriginalTransactionID *uuid.UUID      `json:"original_transaction_id,omitempty"`
	TransferGroupID       *uuid.UUID      `json:"transfer_group_id,omitempty"`
	CreatedAt             time.Time       `json:"created_at"`
	Splits                []Split         `json:"splits,omitempty"`
}

func (t *Transaction) prepareJSON() {
	t.AmountText = t.Amount.StringFixed(currencyScale(t.Currency))
	for index := range t.Splits {
		t.Splits[index].AmountText = t.Splits[index].Amount.StringFixed(currencyScale(t.Currency))
	}
}

type Posting struct {
	ID            uuid.UUID
	AccountID     uuid.UUID
	NaturalEffect decimal.Decimal
	Currency      string
	Role          string
}

type Split struct {
	ID         uuid.UUID       `json:"id"`
	CategoryID uuid.UUID       `json:"category_id"`
	Amount     decimal.Decimal `json:"-"`
	AmountText string          `json:"amount"`
	Notes      string          `json:"notes,omitempty"`
}

type TransactionWrite struct {
	Transaction  Transaction
	Postings     []Posting
	Splits       []Split
	Rate         *decimal.Decimal
	RateDate     *time.Time
	RateProvider string
}

func currencyScale(currency string) int32 {
	if currency == "JPY" {
		return 0
	}
	if currency == "BTC" {
		return 8
	}
	return 2
}
