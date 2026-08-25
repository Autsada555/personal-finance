package ledger

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/srkcp/personal-finance/apps/api/internal/finance"
)

type idempotencyRecord struct {
	hash       []byte
	resourceID *uuid.UUID
}

type memoryStore struct {
	accounts     map[uuid.UUID]Account
	transactions map[uuid.UUID]Transaction
	categories   map[uuid.UUID]struct {
		userID   uuid.UUID
		kind     string
		archived bool
	}
	writes        []TransactionWrite
	idempotencies map[string]idempotencyRecord
}

func newMemoryStore() *memoryStore {
	return &memoryStore{accounts: map[uuid.UUID]Account{}, transactions: map[uuid.UUID]Transaction{}, categories: map[uuid.UUID]struct {
		userID   uuid.UUID
		kind     string
		archived bool
	}{}, idempotencies: map[string]idempotencyRecord{}}
}

func (m *memoryStore) WithinTransaction(ctx context.Context, fn func(Store) error) error {
	return fn(m)
}
func (m *memoryStore) CreateAccount(_ context.Context, account Account) error {
	m.accounts[account.ID] = account
	return nil
}
func (m *memoryStore) ListAccounts(_ context.Context, userID uuid.UUID, includeArchived bool) ([]Account, error) {
	var result []Account
	for _, account := range m.accounts {
		if account.UserID == userID && (includeArchived || !account.Archived) {
			result = append(result, account)
		}
	}
	return result, nil
}
func (m *memoryStore) GetAccount(_ context.Context, userID, accountID uuid.UUID, _ bool) (Account, error) {
	account, ok := m.accounts[accountID]
	if !ok || account.UserID != userID {
		return Account{}, ErrNotFound
	}
	return account, nil
}
func (m *memoryStore) ArchiveAccount(_ context.Context, userID, accountID uuid.UUID, _ time.Time) error {
	account, err := m.GetAccount(context.Background(), userID, accountID, false)
	if err != nil {
		return err
	}
	account.Archived = true
	m.accounts[accountID] = account
	return nil
}
func (m *memoryStore) InsertTransaction(_ context.Context, write TransactionWrite) error {
	m.writes = append(m.writes, write)
	m.transactions[write.Transaction.ID] = write.Transaction
	return nil
}
func (m *memoryStore) GetTransaction(_ context.Context, userID, transactionID uuid.UUID) (Transaction, error) {
	transaction, ok := m.transactions[transactionID]
	if !ok || transaction.UserID != userID {
		return Transaction{}, ErrNotFound
	}
	return transaction, nil
}
func (m *memoryStore) GetCategoryKind(_ context.Context, userID, categoryID uuid.UUID) (string, bool, error) {
	category, ok := m.categories[categoryID]
	if !ok || category.userID != userID {
		return "", false, ErrNotFound
	}
	return category.kind, category.archived, nil
}
func (m *memoryStore) SumPostedRefunds(_ context.Context, userID, originalID uuid.UUID) (decimal.Decimal, error) {
	total := decimal.Zero
	for _, transaction := range m.transactions {
		if transaction.UserID == userID && transaction.OriginalTransactionID != nil && *transaction.OriginalTransactionID == originalID && transaction.Type == "refund" && transaction.Status == "posted" {
			total = total.Add(transaction.Amount)
		}
	}
	return total, nil
}
func (m *memoryStore) ListTransactions(_ context.Context, userID uuid.UUID, _ int) ([]Transaction, error) {
	var result []Transaction
	for _, transaction := range m.transactions {
		if transaction.UserID == userID {
			result = append(result, transaction)
		}
	}
	return result, nil
}
func (m *memoryStore) VoidTransaction(_ context.Context, userID, transactionID uuid.UUID, _ string, _ time.Time) error {
	transaction, err := m.GetTransaction(context.Background(), userID, transactionID)
	if err != nil {
		return err
	}
	transaction.Status = "void"
	m.transactions[transactionID] = transaction
	return nil
}
func (m *memoryStore) ClaimIdempotency(_ context.Context, userID uuid.UUID, operation, key string, hash []byte, _ time.Time) (*uuid.UUID, error) {
	compound := userID.String() + ":" + operation + ":" + key
	record, exists := m.idempotencies[compound]
	if !exists {
		m.idempotencies[compound] = idempotencyRecord{hash: append([]byte(nil), hash...)}
		return nil, nil
	}
	if !bytes.Equal(record.hash, hash) || record.resourceID == nil {
		return nil, ErrIdempotencyConflict
	}
	return record.resourceID, nil
}
func (m *memoryStore) CompleteIdempotency(_ context.Context, userID uuid.UUID, operation, key string, resourceID uuid.UUID) error {
	compound := userID.String() + ":" + operation + ":" + key
	record := m.idempotencies[compound]
	record.resourceID = &resourceID
	m.idempotencies[compound] = record
	return nil
}

func testAccount(userID uuid.UUID, side finance.AccountSide, currency string) Account {
	return Account{
		ID: uuid.New(), UserID: userID, Name: "Test", Type: "bank", Side: side, Currency: currency,
		OpeningBalance: decimal.Zero, CalculatedBalance: decimal.Zero,
		OpeningDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), CreatedAt: time.Now(),
	}
}

func testCategory(store *memoryStore, userID uuid.UUID, kind string) uuid.UUID {
	id := uuid.New()
	store.categories[id] = struct {
		userID   uuid.UUID
		kind     string
		archived bool
	}{userID: userID, kind: kind}
	return id
}

func TestCreateExpenseUsesLiabilityNaturalBalance(t *testing.T) {
	store := newMemoryStore()
	userID := uuid.New()
	card := testAccount(userID, finance.LiabilitySide, "THB")
	store.accounts[card.ID] = card
	service := NewService(store)
	categoryID := testCategory(store, userID, "expense")
	transaction, err := service.CreateTransaction(context.Background(), userID, "expense-0001", CreateTransactionInput{
		AccountID: card.ID.String(), Type: "expense", Amount: "750.00", Currency: "THB",
		TransactionDate: "2026-08-24", Status: "posted", Description: "Groceries", CategoryID: categoryID.String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if transaction.Type != "expense" || len(store.writes) != 1 || !store.writes[0].Postings[0].NaturalEffect.Equal(decimal.RequireFromString("750")) {
		t.Fatalf("unexpected write: %+v", store.writes)
	}
}

func TestTransferIsAtomicAndNetWorthNeutral(t *testing.T) {
	store := newMemoryStore()
	userID := uuid.New()
	bank := testAccount(userID, finance.AssetSide, "THB")
	card := testAccount(userID, finance.LiabilitySide, "THB")
	store.accounts[bank.ID] = bank
	store.accounts[card.ID] = card
	service := NewService(store)
	_, err := service.CreateTransfer(context.Background(), userID, "transfer-0001", CreateTransferInput{
		SourceAccountID: bank.ID.String(), DestinationAccountID: card.ID.String(), SourceAmount: "5000.00",
		DestinationAmount: "5000.00", Fee: "20.00", TransactionDate: "2026-08-24", Status: "posted",
	})
	if err != nil {
		t.Fatal(err)
	}
	write := store.writes[0]
	if len(write.Postings) != 3 {
		t.Fatalf("posting count = %d, want 3", len(write.Postings))
	}
	sourceNW, _ := finance.NetWorthEffect(bank.Side, write.Postings[0].NaturalEffect)
	destinationNW, _ := finance.NetWorthEffect(card.Side, write.Postings[1].NaturalEffect)
	feeNW, _ := finance.NetWorthEffect(bank.Side, write.Postings[2].NaturalEffect)
	if !sourceNW.Add(destinationNW).IsZero() || !feeNW.Equal(decimal.RequireFromString("-20")) {
		t.Fatalf("unexpected net worth effects: %s %s %s", sourceNW, destinationNW, feeNW)
	}
}

func TestIdempotentTransactionReturnsExistingResult(t *testing.T) {
	store := newMemoryStore()
	userID := uuid.New()
	account := testAccount(userID, finance.AssetSide, "THB")
	store.accounts[account.ID] = account
	service := NewService(store)
	categoryID := testCategory(store, userID, "income")
	input := CreateTransactionInput{AccountID: account.ID.String(), Type: "income", Amount: "1000.00", Currency: "THB", TransactionDate: "2026-08-24", Status: "posted", CategoryID: categoryID.String()}
	first, err := service.CreateTransaction(context.Background(), userID, "income-00001", input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.CreateTransaction(context.Background(), userID, "income-00001", input)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID || len(store.writes) != 1 {
		t.Fatalf("idempotent call created duplicate: first=%s second=%s writes=%d", first.ID, second.ID, len(store.writes))
	}
	input.Amount = "2000.00"
	if _, err := service.CreateTransaction(context.Background(), userID, "income-00001", input); err != ErrIdempotencyConflict {
		t.Fatalf("different input error = %v, want idempotency conflict", err)
	}
}

func TestOwnershipIsEnforcedByStoreLookup(t *testing.T) {
	store := newMemoryStore()
	owner := uuid.New()
	attacker := uuid.New()
	account := testAccount(owner, finance.AssetSide, "THB")
	store.accounts[account.ID] = account
	service := NewService(store)
	categoryID := testCategory(store, attacker, "expense")
	_, err := service.CreateTransaction(context.Background(), attacker, "attack-00001", CreateTransactionInput{
		AccountID: account.ID.String(), Type: "expense", Amount: "1.00", Currency: "THB", TransactionDate: "2026-08-24", CategoryID: categoryID.String(),
	})
	if err != ErrNotFound {
		t.Fatalf("cross-user create error = %v, want not found", err)
	}
}

func TestRefundMustReferenceOriginalExpense(t *testing.T) {
	store := newMemoryStore()
	userID := uuid.New()
	account := testAccount(userID, finance.AssetSide, "THB")
	store.accounts[account.ID] = account
	service := NewService(store)
	_, err := service.CreateTransaction(context.Background(), userID, "refund-0001", CreateTransactionInput{
		AccountID: account.ID.String(), Type: "refund", Amount: "100.00", Currency: "THB", TransactionDate: "2026-08-24",
	})
	if err == nil {
		t.Fatal("refund without original transaction was accepted")
	}
}
