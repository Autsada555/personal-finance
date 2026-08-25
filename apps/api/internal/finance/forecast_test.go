package finance

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func TestLinearForecastAndZeroElapsed(t *testing.T) {
	forecast, err := ProjectSpending(decimal.RequireFromString("3500"), decimal.RequireFromString("6000"), 14, 30)
	if err != nil {
		t.Fatal(err)
	}
	if !forecast.Projected.Equal(decimal.RequireFromString("7500")) || !forecast.ExpectedOverBudget.Equal(decimal.RequireFromString("1500")) {
		t.Fatalf("unexpected forecast: %+v", forecast)
	}
	none, err := ProjectSpending(decimal.Zero, decimal.NewFromInt(100), 0, 30)
	if err != nil || none != nil {
		t.Fatalf("zero elapsed forecast=%+v err=%v", none, err)
	}
}
func TestDebtSnowballSimulationClosesBalances(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	simulation, err := SimulateDebtPayoff([]DebtSimulationInput{{ID: first, Name: "small", Balance: decimal.NewFromInt(1000), AnnualRate: decimal.Zero, MinimumPayment: decimal.NewFromInt(100)}, {ID: second, Name: "large", Balance: decimal.NewFromInt(2000), AnnualRate: decimal.Zero, MinimumPayment: decimal.NewFromInt(100)}}, decimal.NewFromInt(100), PayoffSnowball, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(simulation.Months) != 10 || !simulation.Months[len(simulation.Months)-1].RemainingBalance.IsZero() || !simulation.TotalPaid.Equal(decimal.NewFromInt(3000)) {
		t.Fatalf("unexpected simulation: months=%d paid=%s remaining=%s", len(simulation.Months), simulation.TotalPaid, simulation.Months[len(simulation.Months)-1].RemainingBalance)
	}
}
func TestAnnualizedSubscription(t *testing.T) {
	value, err := AnnualizedSubscription(decimal.NewFromInt(100), "monthly")
	if err != nil || !value.Equal(decimal.NewFromInt(1200)) {
		t.Fatalf("annualized=%s err=%v", value, err)
	}
}
