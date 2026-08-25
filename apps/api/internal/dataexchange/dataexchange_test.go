package dataexchange

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type memoryStore struct {
	userID, accountID uuid.UUID
	item              Import
	rows              []Row
}

func (m *memoryStore) OwnsAccount(_ context.Context, userID, accountID uuid.UUID) (bool, error) {
	return userID == m.userID && accountID == m.accountID, nil
}
func (m *memoryStore) CreatePreview(_ context.Context, item Import, rows []Row) error {
	m.item = item
	m.rows = rows
	return nil
}
func (m *memoryStore) GetImport(context.Context, uuid.UUID, uuid.UUID) (Import, error) {
	return m.item, nil
}
func (m *memoryStore) ValidRows(context.Context, uuid.UUID, uuid.UUID) ([]Row, error) {
	return m.rows, nil
}
func (m *memoryStore) MarkConfirmed(context.Context, uuid.UUID, uuid.UUID, int, time.Time) error {
	return nil
}
func (m *memoryStore) Export(context.Context, uuid.UUID, time.Time) ([]byte, error) {
	return []byte(`{}`), nil
}
func TestCSVPreviewValidatesRowsAndNeverRounds(t *testing.T) {
	store := &memoryStore{userID: uuid.New(), accountID: uuid.New()}
	service := NewService(store, nil)
	categoryID := uuid.NewString()
	csvText := "transaction_date,type,amount,currency_code,category_id,description\n2026-08-24,expense,10.25,THB," + categoryID + ",Lunch\n2026-08-24,expense,10.257,THB," + categoryID + ",Invalid precision\n"
	preview, err := service.PreviewCSV(context.Background(), store.userID, store.accountID.String(), "test.csv", strings.NewReader(csvText))
	if err != nil {
		t.Fatal(err)
	}
	if preview.Import.TotalCount != 2 || preview.Import.ValidCount != 1 || preview.Import.InvalidCount != 1 || preview.Rows[1].ErrorCode != "INVALID_AMOUNT" {
		t.Fatalf("unexpected preview: %+v", preview)
	}
}
func TestCSVPreviewRejectsCrossUserAccount(t *testing.T) {
	store := &memoryStore{userID: uuid.New(), accountID: uuid.New()}
	service := NewService(store, nil)
	_, err := service.PreviewCSV(context.Background(), uuid.New(), store.accountID.String(), "test.csv", strings.NewReader("transaction_date,type,amount,currency_code,category_id\n"))
	if err != ErrNotFound {
		t.Fatalf("cross-user account error=%v", err)
	}
}
