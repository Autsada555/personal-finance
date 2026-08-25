package reports

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type memoryStore struct {
	accounts []AccountTotals
	flows    []FlowTotals
}

func (m memoryStore) AccountTotals(context.Context, uuid.UUID, time.Time) ([]AccountTotals, error) {
	return m.accounts, nil
}
func (m memoryStore) FlowTotals(context.Context, uuid.UUID, time.Time, time.Time) ([]FlowTotals, error) {
	return m.flows, nil
}

func TestDashboardKeepsCurrenciesSeparateAndCalculatesSavings(t *testing.T) {
	service := NewService(memoryStore{
		accounts: []AccountTotals{{Currency: "THB", Assets: decimal.RequireFromString("120000"), Liabilities: decimal.RequireFromString("20000"), CashAvailable: decimal.RequireFromString("50000")}, {Currency: "USD", Assets: decimal.RequireFromString("100")}},
		flows:    []FlowTotals{{Currency: "THB", Income: decimal.RequireFromString("50000"), GrossExpense: decimal.RequireFromString("32000"), Refunds: decimal.RequireFromString("2000")}},
	})
	result, err := service.Dashboard(context.Background(), uuid.New(), time.Date(2026, 8, 24, 0, 0, 0, 0, time.FixedZone("ICT", 7*60*60)))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Currencies) != 2 || result.Currencies[0].Currency != "THB" || result.Currencies[0].NetWorth != "100000" || result.Currencies[0].Savings != "20000" || result.Currencies[0].SavingsRate == nil || *result.Currencies[0].SavingsRate != "40" {
		t.Fatalf("unexpected dashboard: %+v", result)
	}
	if result.PeriodStart != "2026-08-01" || result.PeriodEnd != "2026-08-31" {
		t.Fatalf("unexpected period: %+v", result)
	}
}
