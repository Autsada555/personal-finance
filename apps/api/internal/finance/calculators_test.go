package finance

import (
	"testing"

	"github.com/google/uuid"
)

func TestAmortizationClosesAtZero(t *testing.T) {
	rows, err := Amortize(d("120000"), d("0.06"), 12, 12, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 12 || !rows[len(rows)-1].RemainingBalance.IsZero() {
		t.Fatalf("unexpected amortization result: last=%+v", rows[len(rows)-1])
	}
	principalTotal := d("0")
	for _, row := range rows {
		principalTotal = principalTotal.Add(row.Principal)
	}
	if !principalTotal.Equal(d("120000")) {
		t.Fatalf("principal total = %s", principalTotal)
	}
}

func TestFIFOCostBasis(t *testing.T) {
	lots := []Lot{
		{ID: uuid.New(), Quantity: d("10"), TotalCost: d("1010")},
		{ID: uuid.New(), Quantity: d("5"), TotalCost: d("605")},
	}
	result, err := SellFIFO(lots, d("12"), d("150"), d("12"))
	if err != nil {
		t.Fatal(err)
	}
	if !result.CostBasisSold.Equal(d("1252")) || !result.NetProceeds.Equal(d("1788")) || !result.RealizedGain.Equal(d("536")) {
		t.Fatalf("unexpected FIFO result: %+v", result)
	}
	if len(result.RemainingLots) != 1 || !result.RemainingLots[0].Quantity.Equal(d("3")) || !result.RemainingLots[0].TotalCost.Equal(d("363")) {
		t.Fatalf("unexpected remaining lots: %+v", result.RemainingLots)
	}
}

func TestNetWorth(t *testing.T) {
	value, err := CalculateNetWorth([]ValuedBalance{
		{Value: d("200000"), Side: AssetSide},
		{Value: d("300000"), Side: AssetSide},
		{Value: d("20000"), Side: LiabilitySide},
		{Value: d("80000"), Side: LiabilitySide},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !value.Equal(d("400000")) {
		t.Fatalf("net worth = %s, want 400000", value)
	}
}

func TestDividend(t *testing.T) {
	result, err := CalculateDividend(d("1000"), d("100"), d("10"))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Net.Equal(d("890")) {
		t.Fatalf("net dividend = %s", result.Net)
	}
}
