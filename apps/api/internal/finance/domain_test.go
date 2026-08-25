package finance

import (
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

func d(value string) decimal.Decimal { return decimal.RequireFromString(value) }

func TestMoneyPrecision(t *testing.T) {
	if _, err := ParseMoney("10.25", "THB", false); err != nil {
		t.Fatalf("valid THB amount rejected: %v", err)
	}
	if _, err := ParseMoney("10.257", "THB", false); err == nil {
		t.Fatal("excess THB precision accepted")
	}
	if _, err := ParseMoney("1", "UNKNOWN", false); err == nil {
		t.Fatal("unsupported currency accepted")
	}
}

func TestCalculatedBalanceExcludesPendingAndVoid(t *testing.T) {
	account := Account{ID: uuid.New(), Side: AssetSide, OpeningBalance: d("1000")}
	other := uuid.New()
	postings := []Posting{
		{AccountID: account.ID, NaturalEffect: d("500"), Posted: true},
		{AccountID: account.ID, NaturalEffect: d("-200"), Posted: false},
		{AccountID: account.ID, NaturalEffect: d("-300"), Posted: true, Void: true},
		{AccountID: other, NaturalEffect: d("100"), Posted: true},
	}
	if got := CalculatedBalance(account, postings); !got.Equal(d("1500")) {
		t.Fatalf("balance = %s, want 1500", got)
	}
}

func TestIncomeAndExpenseHaveConsistentNetWorthEffects(t *testing.T) {
	for _, side := range []AccountSide{AssetSide, LiabilitySide} {
		income, _ := IncomeEffect(side, d("750"))
		expense, _ := ExpenseEffect(side, d("750"))
		incomeNW, _ := NetWorthEffect(side, income)
		expenseNW, _ := NetWorthEffect(side, expense)
		if !incomeNW.Equal(d("750")) || !expenseNW.Equal(d("-750")) {
			t.Fatalf("side %s produced income %s expense %s", side, incomeNW, expenseNW)
		}
	}
}

func TestTransferPrincipalDoesNotChangeNetWorth(t *testing.T) {
	tests := []struct{ source, destination AccountSide }{
		{AssetSide, AssetSide}, {AssetSide, LiabilitySide}, {LiabilitySide, AssetSide},
	}
	for _, test := range tests {
		source := Account{ID: uuid.New(), Side: test.source}
		destination := Account{ID: uuid.New(), Side: test.destination}
		effects, err := NewTransferEffects(source, destination, d("5000"), d("5000"), decimal.Zero)
		if err != nil {
			t.Fatal(err)
		}
		sourceNW, _ := NetWorthEffect(source.Side, effects.Source)
		destinationNW, _ := NetWorthEffect(destination.Side, effects.Destination)
		if !sourceNW.Add(destinationNW).IsZero() {
			t.Fatalf("transfer %s to %s changed net worth", test.source, test.destination)
		}
	}
}

func TestTransferFeeReducesNetWorth(t *testing.T) {
	source := Account{ID: uuid.New(), Side: AssetSide}
	destination := Account{ID: uuid.New(), Side: AssetSide}
	effects, _ := NewTransferEffects(source, destination, d("5000"), d("5000"), d("20"))
	feeNW, _ := NetWorthEffect(source.Side, effects.FeeExpense)
	if !feeNW.Equal(d("-20")) {
		t.Fatalf("fee net worth effect = %s, want -20", feeNW)
	}
}

func TestSplitTotalsMustMatchExactly(t *testing.T) {
	valid := []Split{{ID: uuid.New(), Amount: d("600")}, {ID: uuid.New(), Amount: d("300")}, {ID: uuid.New(), Amount: d("100")}}
	if err := ValidateSplits(d("1000"), valid); err != nil {
		t.Fatalf("valid splits rejected: %v", err)
	}
	invalid := append([]Split(nil), valid...)
	invalid[2].Amount = d("200")
	if err := ValidateSplits(d("1000"), invalid); err == nil {
		t.Fatal("invalid splits accepted")
	}
}

func TestBudgetAndRollover(t *testing.T) {
	positive, _ := RolloverAmount(RolloverPositive, d("-500"))
	full, _ := RolloverAmount(RolloverFull, d("-500"))
	if !positive.IsZero() || !full.Equal(d("-500")) {
		t.Fatalf("unexpected rollover positive=%s full=%s", positive, full)
	}
	summary, err := CalculateBudget(d("6000"), decimal.Zero, d("4250"), d("200"))
	if err != nil {
		t.Fatal(err)
	}
	if !summary.Spent.Equal(d("4050")) || !summary.Remaining.Equal(d("1950")) || summary.UsagePercent == nil || !summary.UsagePercent.Equal(d("67.5")) {
		t.Fatalf("unexpected budget summary: %+v", summary)
	}
}

func TestSavingsRateHandlesZeroIncome(t *testing.T) {
	summary, _ := CalculateSavings(d("50000"), d("32000"), d("2000"))
	if !summary.Savings.Equal(d("20000")) || summary.RatePercent == nil || !summary.RatePercent.Equal(d("40")) {
		t.Fatalf("unexpected savings summary: %+v", summary)
	}
	zero, _ := CalculateSavings(decimal.Zero, d("100"), decimal.Zero)
	if zero.RatePercent != nil {
		t.Fatal("zero income must produce no savings rate")
	}
}

func TestAllocationPreservesOriginalAmount(t *testing.T) {
	ids := []uuid.UUID{uuid.MustParse("00000000-0000-0000-0000-000000000001"), uuid.MustParse("00000000-0000-0000-0000-000000000002"), uuid.MustParse("00000000-0000-0000-0000-000000000003")}
	allocations := []Allocation{{ID: ids[0], Weight: d("1")}, {ID: ids[1], Weight: d("1")}, {ID: ids[2], Weight: d("1")}}
	result, err := Allocate(d("10.00"), 2, allocations)
	if err != nil {
		t.Fatal(err)
	}
	total := result[ids[0]].Add(result[ids[1]]).Add(result[ids[2]])
	if !total.Equal(d("10")) || !result[ids[0]].Equal(d("3.34")) {
		t.Fatalf("allocation = %#v, total %s", result, total)
	}
}
