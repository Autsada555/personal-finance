package portfolio

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

type memoryStore struct {
	userID     uuid.UUID
	accountID  uuid.UUID
	securities map[uuid.UUID]Security
	events     []Event
	prices     map[uuid.UUID]Price
}

func (m *memoryStore) OwnsInvestmentAccount(_ context.Context, userID, accountID uuid.UUID) (bool, error) {
	return userID == m.userID && accountID == m.accountID, nil
}
func (m *memoryStore) CreateSecurity(_ context.Context, v Security) error {
	m.securities[v.ID] = v
	return nil
}
func (m *memoryStore) GetSecurity(_ context.Context, userID, id uuid.UUID) (Security, error) {
	v, ok := m.securities[id]
	if !ok || v.UserID != userID {
		return Security{}, ErrNotFound
	}
	return v, nil
}
func (m *memoryStore) ListSecurities(_ context.Context, userID uuid.UUID) ([]Security, error) {
	out := []Security{}
	for _, v := range m.securities {
		if v.UserID == userID {
			out = append(out, v)
		}
	}
	return out, nil
}
func (m *memoryStore) CreateEvent(_ context.Context, v Event) error {
	m.events = append(m.events, v)
	return nil
}
func (m *memoryStore) ListEvents(_ context.Context, userID uuid.UUID, securityID *uuid.UUID) ([]Event, error) {
	out := []Event{}
	for _, v := range m.events {
		if v.UserID == userID && (securityID == nil || (v.SecurityID != nil && *v.SecurityID == *securityID)) {
			out = append(out, v)
		}
	}
	return out, nil
}
func (m *memoryStore) ListAccountSecurityEvents(_ context.Context, userID, accountID, securityID uuid.UUID) ([]Event, error) {
	out := []Event{}
	for _, v := range m.events {
		if v.UserID == userID && v.AccountID == accountID && v.SecurityID != nil && *v.SecurityID == securityID {
			out = append(out, v)
		}
	}
	return out, nil
}
func (m *memoryStore) UpsertPrice(_ context.Context, v Price) error {
	m.prices[v.SecurityID] = v
	return nil
}
func (m *memoryStore) LatestPrices(context.Context, uuid.UUID) (map[uuid.UUID]Price, error) {
	return m.prices, nil
}
func newStore() *memoryStore {
	return &memoryStore{userID: uuid.New(), accountID: uuid.New(), securities: map[uuid.UUID]Security{}, prices: map[uuid.UUID]Price{}}
}
func TestFIFOHoldingsAndOversellProtection(t *testing.T) {
	store := newStore()
	security := Security{ID: uuid.New(), UserID: store.userID, Symbol: "ABC", Name: "ABC", AssetType: "stock", Currency: "THB", CreatedAt: time.Now()}
	store.securities[security.ID] = security
	service := NewService(store)
	base := EventInput{AccountID: store.accountID.String(), SecurityID: security.ID.String(), Currency: "THB", Date: "2026-08-01"}
	buy := base
	buy.Type = "buy"
	buy.Quantity = "10"
	buy.UnitPrice = "100"
	buy.Fees = "10"
	if _, err := service.CreateEvent(context.Background(), store.userID, buy); err != nil {
		t.Fatal(err)
	}
	sell := base
	sell.Type = "sell"
	sell.Quantity = "4"
	sell.UnitPrice = "120"
	sell.Fees = "4"
	if _, err := service.CreateEvent(context.Background(), store.userID, sell); err != nil {
		t.Fatal(err)
	}
	holdings, err := service.Holdings(context.Background(), store.userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(holdings) != 1 || holdings[0].Quantity != "6" || holdings[0].CostBasis != "606" || holdings[0].RealizedGain != "72" {
		t.Fatalf("unexpected holding: %+v", holdings)
	}
	sell.Quantity = "7"
	if _, err := service.CreateEvent(context.Background(), store.userID, sell); err == nil {
		t.Fatal("oversell accepted")
	}
}
func TestManualPriceMustMatchSecurityCurrency(t *testing.T) {
	store := newStore()
	security := Security{ID: uuid.New(), UserID: store.userID, Currency: "USD"}
	store.securities[security.ID] = security
	service := NewService(store)
	if _, err := service.SetManualPrice(context.Background(), store.userID, security.ID.String(), PriceInput{Price: "10", Currency: "THB", PriceTimestamp: "2026-08-24T00:00:00Z"}); err == nil {
		t.Fatal("mismatched price currency accepted")
	}
}
