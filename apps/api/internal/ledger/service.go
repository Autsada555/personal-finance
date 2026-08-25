package ledger

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/srkcp/personal-finance/apps/api/internal/finance"
)

type Store interface {
	WithinTransaction(context.Context, func(Store) error) error
	CreateAccount(context.Context, Account) error
	ListAccounts(context.Context, uuid.UUID, bool) ([]Account, error)
	GetAccount(context.Context, uuid.UUID, uuid.UUID, bool) (Account, error)
	ArchiveAccount(context.Context, uuid.UUID, uuid.UUID, time.Time) error
	InsertTransaction(context.Context, TransactionWrite) error
	GetTransaction(context.Context, uuid.UUID, uuid.UUID) (Transaction, error)
	GetCategoryKind(context.Context, uuid.UUID, uuid.UUID) (string, bool, error)
	SumPostedRefunds(context.Context, uuid.UUID, uuid.UUID) (decimal.Decimal, error)
	ListTransactions(context.Context, uuid.UUID, int) ([]Transaction, error)
	VoidTransaction(context.Context, uuid.UUID, uuid.UUID, string, time.Time) error
	ClaimIdempotency(context.Context, uuid.UUID, string, string, []byte, time.Time) (*uuid.UUID, error)
	CompleteIdempotency(context.Context, uuid.UUID, string, string, uuid.UUID) error
}

type Service struct {
	store Store
	now   func() time.Time
}

type CreateAccountInput struct {
	Name             string
	Type             string
	Side             string
	Currency         string
	OpeningBalance   string
	OpeningDate      string
	Institution      string
	MaskedIdentifier string
	Notes            string
}

type SplitInput struct {
	CategoryID string `json:"category_id"`
	Amount     string `json:"amount"`
	Notes      string `json:"notes"`
}

type CreateTransactionInput struct {
	AccountID             string       `json:"account_id"`
	Type                  string       `json:"type"`
	Amount                string       `json:"amount"`
	Currency              string       `json:"currency_code"`
	CategoryID            string       `json:"category_id"`
	TransactionDate       string       `json:"transaction_date"`
	Description           string       `json:"description"`
	Notes                 string       `json:"notes"`
	Reference             string       `json:"reference"`
	Status                string       `json:"status"`
	OriginalTransactionID string       `json:"original_transaction_id"`
	AdjustmentEffect      string       `json:"adjustment_effect"`
	Splits                []SplitInput `json:"splits"`
}

type CreateTransferInput struct {
	SourceAccountID      string `json:"source_account_id"`
	DestinationAccountID string `json:"destination_account_id"`
	SourceAmount         string `json:"source_amount"`
	DestinationAmount    string `json:"destination_amount"`
	Fee                  string `json:"fee"`
	TransactionDate      string `json:"transaction_date"`
	Description          string `json:"description"`
	Notes                string `json:"notes"`
	Status               string `json:"status"`
	ExchangeRate         string `json:"exchange_rate"`
	ExchangeRateDate     string `json:"exchange_rate_date"`
	ExchangeRateProvider string `json:"exchange_rate_provider"`
}

func NewService(store Store) Service {
	return Service{store: store, now: time.Now}
}

func (s Service) CreateAccount(ctx context.Context, userID uuid.UUID, input CreateAccountInput) (Account, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 120 {
		return Account{}, errors.New("account name must contain between 1 and 120 characters")
	}
	allowedTypes := map[string]bool{"cash": true, "bank": true, "savings": true, "current": true, "digital_wallet": true, "credit_card": true, "investment": true, "loan": true, "other": true}
	if !allowedTypes[input.Type] {
		return Account{}, errors.New("account type is invalid")
	}
	side := finance.AccountSide(input.Side)
	if input.Side == "" {
		side = finance.AssetSide
		if input.Type == "credit_card" || input.Type == "loan" {
			side = finance.LiabilitySide
		}
	}
	if _, err := side.Multiplier(); err != nil {
		return Account{}, err
	}
	if (input.Type == "credit_card" || input.Type == "loan") && side != finance.LiabilitySide {
		return Account{}, errors.New("credit card and loan accounts must use liability balance side")
	}
	money, err := finance.ParseMoney(defaultString(input.OpeningBalance, "0"), input.Currency, true)
	if err != nil {
		return Account{}, err
	}
	openingDate, err := parseDate(input.OpeningDate)
	if err != nil {
		return Account{}, errors.New("opening date must use YYYY-MM-DD")
	}
	now := s.now().UTC()
	account := Account{
		ID: uuid.New(), UserID: userID, Name: name, Type: input.Type, Side: side,
		Currency: money.Currency, OpeningBalance: money.Amount, CalculatedBalance: money.Amount,
		OpeningDate: openingDate, Institution: strings.TrimSpace(input.Institution),
		MaskedIdentifier: strings.TrimSpace(input.MaskedIdentifier), Notes: strings.TrimSpace(input.Notes), CreatedAt: now,
	}
	if err := s.store.CreateAccount(ctx, account); err != nil {
		return Account{}, err
	}
	account.prepareJSON()
	return account, nil
}

func (s Service) ListAccounts(ctx context.Context, userID uuid.UUID, includeArchived bool) ([]Account, error) {
	accounts, err := s.store.ListAccounts(ctx, userID, includeArchived)
	for index := range accounts {
		accounts[index].prepareJSON()
	}
	return accounts, err
}

func (s Service) ArchiveAccount(ctx context.Context, userID, accountID uuid.UUID) error {
	return s.store.ArchiveAccount(ctx, userID, accountID, s.now().UTC())
}

func (s Service) CreateTransaction(ctx context.Context, userID uuid.UUID, idempotencyKey string, input CreateTransactionInput) (Transaction, error) {
	if err := validateIdempotencyKey(idempotencyKey); err != nil {
		return Transaction{}, err
	}
	accountID, err := uuid.Parse(input.AccountID)
	if err != nil {
		return Transaction{}, errors.New("account ID is invalid")
	}
	requestHash := hashInput(input)
	var result Transaction
	err = s.store.WithinTransaction(ctx, func(store Store) error {
		existing, err := store.ClaimIdempotency(ctx, userID, "create_transaction", idempotencyKey, requestHash, s.now().UTC().Add(24*time.Hour))
		if err != nil {
			return err
		}
		if existing != nil {
			result, err = store.GetTransaction(ctx, userID, *existing)
			return err
		}
		account, err := store.GetAccount(ctx, userID, accountID, true)
		if err != nil {
			return err
		}
		if account.Archived {
			return ErrArchivedAccount
		}
		if err := validateTransactionReferences(ctx, store, userID, account, input); err != nil {
			return err
		}
		write, err := s.buildTransaction(userID, account, input)
		if err != nil {
			return err
		}
		if err := store.InsertTransaction(ctx, write); err != nil {
			return err
		}
		if err := store.CompleteIdempotency(ctx, userID, "create_transaction", idempotencyKey, write.Transaction.ID); err != nil {
			return err
		}
		result = write.Transaction
		result.Splits = write.Splits
		return nil
	})
	if err != nil {
		return Transaction{}, err
	}
	result.prepareJSON()
	return result, nil
}

func validateTransactionReferences(ctx context.Context, store Store, userID uuid.UUID, account Account, input CreateTransactionInput) error {
	if input.Type == "income" || input.Type == "expense" {
		if input.CategoryID == "" {
			return errors.New("income and expense transactions require a category")
		}
	}
	if input.CategoryID != "" {
		categoryID, err := uuid.Parse(input.CategoryID)
		if err != nil {
			return errors.New("category ID is invalid")
		}
		kind, archived, err := store.GetCategoryKind(ctx, userID, categoryID)
		if err != nil {
			return err
		}
		if archived {
			return errors.New("archived category cannot receive new transactions")
		}
		wanted := input.Type
		if input.Type == "refund" {
			wanted = "expense"
		}
		if input.Type != "adjustment" && kind != "both" && kind != wanted {
			return errors.New("category kind does not match transaction type")
		}
	}
	for _, split := range input.Splits {
		categoryID, err := uuid.Parse(split.CategoryID)
		if err != nil {
			return errors.New("split category ID is invalid")
		}
		kind, archived, err := store.GetCategoryKind(ctx, userID, categoryID)
		if err != nil {
			return err
		}
		wanted := input.Type
		if input.Type == "refund" {
			wanted = "expense"
		}
		if archived || (kind != "both" && kind != wanted) {
			return errors.New("split category is incompatible or archived")
		}
	}
	if input.Type != "refund" {
		return nil
	}
	originalID, err := uuid.Parse(input.OriginalTransactionID)
	if err != nil {
		return errors.New("refund must reference the original expense")
	}
	original, err := store.GetTransaction(ctx, userID, originalID)
	if err != nil {
		return err
	}
	if original.Type != "expense" || original.Status != "posted" || original.PrimaryAccountID != account.ID || original.Currency != account.Currency {
		return errors.New("refund original must be a posted expense on the same account and currency")
	}
	amount, err := finance.ParseMoney(input.Amount, input.Currency, false)
	if err != nil {
		return err
	}
	refunded, err := store.SumPostedRefunds(ctx, userID, originalID)
	if err != nil {
		return err
	}
	if refunded.Add(amount.Amount).GreaterThan(original.Amount) {
		return errors.New("refund total cannot exceed the original expense")
	}
	return nil
}

func (s Service) CreateTransfer(ctx context.Context, userID uuid.UUID, idempotencyKey string, input CreateTransferInput) (Transaction, error) {
	if err := validateIdempotencyKey(idempotencyKey); err != nil {
		return Transaction{}, err
	}
	sourceID, sourceErr := uuid.Parse(input.SourceAccountID)
	destinationID, destinationErr := uuid.Parse(input.DestinationAccountID)
	if sourceErr != nil || destinationErr != nil || sourceID == destinationID {
		return Transaction{}, finance.ErrInvalidTransfer
	}
	requestHash := hashInput(input)
	var result Transaction
	err := s.store.WithinTransaction(ctx, func(store Store) error {
		existing, err := store.ClaimIdempotency(ctx, userID, "create_transfer", idempotencyKey, requestHash, s.now().UTC().Add(24*time.Hour))
		if err != nil {
			return err
		}
		if existing != nil {
			result, err = store.GetTransaction(ctx, userID, *existing)
			return err
		}
		ids := []uuid.UUID{sourceID, destinationID}
		sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
		first, err := store.GetAccount(ctx, userID, ids[0], true)
		if err != nil {
			return err
		}
		second, err := store.GetAccount(ctx, userID, ids[1], true)
		if err != nil {
			return err
		}
		source, destination := first, second
		if source.ID != sourceID {
			source, destination = second, first
		}
		if source.Archived || destination.Archived {
			return ErrArchivedAccount
		}
		write, err := s.buildTransfer(userID, source, destination, input)
		if err != nil {
			return err
		}
		if err := store.InsertTransaction(ctx, write); err != nil {
			return err
		}
		if err := store.CompleteIdempotency(ctx, userID, "create_transfer", idempotencyKey, write.Transaction.ID); err != nil {
			return err
		}
		result = write.Transaction
		return nil
	})
	if err != nil {
		return Transaction{}, err
	}
	result.prepareJSON()
	return result, nil
}

func (s Service) ListTransactions(ctx context.Context, userID uuid.UUID, limit int) ([]Transaction, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	transactions, err := s.store.ListTransactions(ctx, userID, limit)
	for index := range transactions {
		transactions[index].prepareJSON()
	}
	return transactions, err
}

func (s Service) VoidTransaction(ctx context.Context, userID, transactionID uuid.UUID, reason string) error {
	reason = strings.TrimSpace(reason)
	if len(reason) < 3 || len(reason) > 500 {
		return errors.New("void reason must contain between 3 and 500 characters")
	}
	return s.store.VoidTransaction(ctx, userID, transactionID, reason, s.now().UTC())
}

func (s Service) buildTransaction(userID uuid.UUID, account Account, input CreateTransactionInput) (TransactionWrite, error) {
	money, err := finance.ParseMoney(input.Amount, input.Currency, false)
	if err != nil || money.Currency != account.Currency {
		return TransactionWrite{}, errors.New("transaction currency must match account currency")
	}
	if input.Status == "" {
		input.Status = "posted"
	}
	if input.Status != "posted" && input.Status != "pending" {
		return TransactionWrite{}, errors.New("transaction status must be posted or pending")
	}
	date, err := parseDate(input.TransactionDate)
	if err != nil || date.Before(account.OpeningDate) {
		return TransactionWrite{}, errors.New("transaction date is invalid or before account opening")
	}
	var effect decimal.Decimal
	switch input.Type {
	case "income":
		effect, err = finance.IncomeEffect(account.Side, money.Amount)
	case "expense":
		effect, err = finance.ExpenseEffect(account.Side, money.Amount)
	case "refund":
		effect, err = finance.RefundEffect(account.Side, money.Amount)
	case "adjustment":
		effect, err = decimal.NewFromString(input.AdjustmentEffect)
		if err == nil && effect.IsZero() {
			err = finance.ErrInvalidAmount
		}
		if strings.TrimSpace(input.Notes) == "" {
			return TransactionWrite{}, errors.New("adjustment requires an explanation")
		}
	default:
		return TransactionWrite{}, errors.New("transaction type must be income, expense, refund, or adjustment")
	}
	if err != nil {
		return TransactionWrite{}, err
	}
	transactionID := uuid.New()
	var categoryID *uuid.UUID
	if input.CategoryID != "" {
		value, parseErr := uuid.Parse(input.CategoryID)
		if parseErr != nil {
			return TransactionWrite{}, errors.New("category ID is invalid")
		}
		categoryID = &value
	}
	var originalID *uuid.UUID
	if input.OriginalTransactionID != "" {
		value, parseErr := uuid.Parse(input.OriginalTransactionID)
		if parseErr != nil {
			return TransactionWrite{}, errors.New("original transaction ID is invalid")
		}
		originalID = &value
	}
	if input.Type == "refund" && originalID == nil {
		return TransactionWrite{}, errors.New("refund must reference the original expense")
	}
	now := s.now().UTC()
	var postedAt *time.Time
	if input.Status == "posted" {
		postedAt = &now
	}
	transaction := Transaction{
		ID: transactionID, UserID: userID, PrimaryAccountID: account.ID, Type: input.Type,
		Amount: money.Amount, Currency: money.Currency, CategoryID: categoryID, TransactionDate: date,
		PostedAt: postedAt, Description: strings.TrimSpace(input.Description), Notes: strings.TrimSpace(input.Notes),
		Reference: strings.TrimSpace(input.Reference), Status: input.Status, Source: "manual",
		OriginalTransactionID: originalID, CreatedAt: now,
	}
	splits, err := parseSplits(money, input.Splits)
	if err != nil {
		return TransactionWrite{}, err
	}
	return TransactionWrite{Transaction: transaction, Postings: []Posting{{ID: uuid.New(), AccountID: account.ID, NaturalEffect: effect, Currency: account.Currency, Role: roleForType(input.Type)}}, Splits: splits}, nil
}

func (s Service) buildTransfer(userID uuid.UUID, source, destination Account, input CreateTransferInput) (TransactionWrite, error) {
	sourceMoney, err := finance.ParseMoney(input.SourceAmount, source.Currency, false)
	if err != nil {
		return TransactionWrite{}, err
	}
	destinationMoney, err := finance.ParseMoney(input.DestinationAmount, destination.Currency, false)
	if err != nil {
		return TransactionWrite{}, err
	}
	fee := decimal.Zero
	if strings.TrimSpace(input.Fee) != "" && strings.TrimSpace(input.Fee) != "0" {
		feeMoney, feeErr := finance.ParseMoney(input.Fee, source.Currency, false)
		if feeErr != nil {
			return TransactionWrite{}, feeErr
		}
		fee = feeMoney.Amount
	}
	var rate *decimal.Decimal
	var rateDate *time.Time
	if source.Currency == destination.Currency {
		if !sourceMoney.Amount.Equal(destinationMoney.Amount) || input.ExchangeRate != "" {
			return TransactionWrite{}, errors.New("same-currency transfer amounts must match and omit exchange rate")
		}
	} else {
		parsedRate, rateErr := decimal.NewFromString(input.ExchangeRate)
		if rateErr != nil || !parsedRate.IsPositive() || strings.TrimSpace(input.ExchangeRateProvider) == "" {
			return TransactionWrite{}, errors.New("multi-currency transfer requires positive rate and provider")
		}
		parsedDate, dateErr := parseDate(input.ExchangeRateDate)
		if dateErr != nil {
			return TransactionWrite{}, errors.New("multi-currency transfer requires rate date")
		}
		rate = &parsedRate
		rateDate = &parsedDate
	}
	effects, err := finance.NewTransferEffects(
		finance.Account{ID: source.ID, Side: source.Side, Currency: source.Currency},
		finance.Account{ID: destination.ID, Side: destination.Side, Currency: destination.Currency},
		sourceMoney.Amount, destinationMoney.Amount, fee,
	)
	if err != nil {
		return TransactionWrite{}, err
	}
	date, err := parseDate(input.TransactionDate)
	if err != nil || date.Before(source.OpeningDate) || date.Before(destination.OpeningDate) {
		return TransactionWrite{}, errors.New("transfer date is invalid or before account opening")
	}
	if input.Status == "" {
		input.Status = "posted"
	}
	if input.Status != "posted" && input.Status != "pending" {
		return TransactionWrite{}, errors.New("transfer status must be posted or pending")
	}
	now := s.now().UTC()
	var postedAt *time.Time
	if input.Status == "posted" {
		postedAt = &now
	}
	groupID := uuid.New()
	transaction := Transaction{
		ID: uuid.New(), UserID: userID, PrimaryAccountID: source.ID, Type: "transfer", Amount: sourceMoney.Amount,
		Currency: sourceMoney.Currency, TransactionDate: date, PostedAt: postedAt, Description: strings.TrimSpace(input.Description),
		Notes: strings.TrimSpace(input.Notes), Status: input.Status, Source: "manual", TransferGroupID: &groupID, CreatedAt: now,
	}
	postings := []Posting{
		{ID: uuid.New(), AccountID: source.ID, NaturalEffect: effects.Source, Currency: source.Currency, Role: "source"},
		{ID: uuid.New(), AccountID: destination.ID, NaturalEffect: effects.Destination, Currency: destination.Currency, Role: "destination"},
	}
	if fee.IsPositive() {
		postings = append(postings, Posting{ID: uuid.New(), AccountID: source.ID, NaturalEffect: effects.FeeExpense, Currency: source.Currency, Role: "fee"})
	}
	return TransactionWrite{Transaction: transaction, Postings: postings, Rate: rate, RateDate: rateDate, RateProvider: strings.TrimSpace(input.ExchangeRateProvider)}, nil
}

func parseSplits(parent finance.Money, inputs []SplitInput) ([]Split, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	splits := make([]Split, 0, len(inputs))
	domainSplits := make([]finance.Split, 0, len(inputs))
	for _, input := range inputs {
		categoryID, err := uuid.Parse(input.CategoryID)
		if err != nil {
			return nil, errors.New("split category ID is invalid")
		}
		money, err := finance.ParseMoney(input.Amount, parent.Currency, false)
		if err != nil {
			return nil, err
		}
		id := uuid.New()
		splits = append(splits, Split{ID: id, CategoryID: categoryID, Amount: money.Amount, Notes: strings.TrimSpace(input.Notes)})
		domainSplits = append(domainSplits, finance.Split{ID: id, Amount: money.Amount})
	}
	if err := finance.ValidateSplits(parent.Amount, domainSplits); err != nil {
		return nil, err
	}
	return splits, nil
}

func parseDate(value string) (time.Time, error) {
	return time.Parse("2006-01-02", value)
}

func roleForType(transactionType string) string {
	if transactionType == "adjustment" {
		return "adjustment"
	}
	return "primary"
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func validateIdempotencyKey(value string) error {
	if len(value) < 8 || len(value) > 128 {
		return errors.New("Idempotency-Key must contain between 8 and 128 characters")
	}
	return nil
}

func hashInput(value any) []byte {
	encoded, _ := json.Marshal(value)
	digest := sha256.Sum256(encoded)
	return digest[:]
}

func transactionError(message string, args ...any) error {
	return fmt.Errorf(message, args...)
}
