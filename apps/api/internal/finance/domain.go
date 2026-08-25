package finance

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

var (
	ErrInvalidAmount   = errors.New("amount is invalid")
	ErrInvalidCurrency = errors.New("currency is unsupported")
	ErrSplitMismatch   = errors.New("split total must equal parent amount")
	ErrInvalidTransfer = errors.New("transfer is invalid")
)

var currencyMinorUnits = map[string]int32{
	"THB": 2,
	"USD": 2,
	"EUR": 2,
	"CNY": 2,
	"JPY": 0,
	"GBP": 2,
	"SGD": 2,
	"AUD": 2,
	"BTC": 8,
}

type Money struct {
	Amount   decimal.Decimal
	Currency string
}

func ParseMoney(raw, currency string, allowNegative bool) (Money, error) {
	currency = strings.ToUpper(strings.TrimSpace(currency))
	minorUnits, ok := currencyMinorUnits[currency]
	if !ok {
		return Money{}, ErrInvalidCurrency
	}
	amount, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || (!allowNegative && !amount.IsPositive()) {
		return Money{}, ErrInvalidAmount
	}
	if fractionalDigits(amount) > minorUnits {
		return Money{}, fmt.Errorf("%w: %s supports at most %d fractional digits", ErrInvalidAmount, currency, minorUnits)
	}
	if amount.Abs().GreaterThan(decimal.RequireFromString("99999999999999999999.99999999")) {
		return Money{}, fmt.Errorf("%w: outside supported range", ErrInvalidAmount)
	}
	return Money{Amount: amount, Currency: currency}, nil
}

func fractionalDigits(value decimal.Decimal) int32 {
	if value.Exponent() >= 0 {
		return 0
	}
	return -value.Exponent()
}

type AccountSide string

const (
	AssetSide     AccountSide = "asset"
	LiabilitySide AccountSide = "liability"
)

func (s AccountSide) Multiplier() (decimal.Decimal, error) {
	switch s {
	case AssetSide:
		return decimal.NewFromInt(1), nil
	case LiabilitySide:
		return decimal.NewFromInt(-1), nil
	default:
		return decimal.Zero, errors.New("account side must be asset or liability")
	}
}

type Account struct {
	ID             uuid.UUID
	Side           AccountSide
	Currency       string
	OpeningBalance decimal.Decimal
}

type Posting struct {
	AccountID     uuid.UUID
	NaturalEffect decimal.Decimal
	Posted        bool
	Void          bool
}

func CalculatedBalance(account Account, postings []Posting) decimal.Decimal {
	balance := account.OpeningBalance
	for _, posting := range postings {
		if posting.AccountID == account.ID && posting.Posted && !posting.Void {
			balance = balance.Add(posting.NaturalEffect)
		}
	}
	return balance
}

func IncomeEffect(side AccountSide, amount decimal.Decimal) (decimal.Decimal, error) {
	if !amount.IsPositive() {
		return decimal.Zero, ErrInvalidAmount
	}
	multiplier, err := side.Multiplier()
	if err != nil {
		return decimal.Zero, err
	}
	return amount.Mul(multiplier), nil
}

func ExpenseEffect(side AccountSide, amount decimal.Decimal) (decimal.Decimal, error) {
	incomeEffect, err := IncomeEffect(side, amount)
	if err != nil {
		return decimal.Zero, err
	}
	return incomeEffect.Neg(), nil
}

func RefundEffect(side AccountSide, amount decimal.Decimal) (decimal.Decimal, error) {
	return IncomeEffect(side, amount)
}

type TransferEffects struct {
	Source      decimal.Decimal
	Destination decimal.Decimal
	FeeExpense  decimal.Decimal
}

func NewTransferEffects(source, destination Account, sourceAmount, destinationAmount, fee decimal.Decimal) (TransferEffects, error) {
	if source.ID == destination.ID || !sourceAmount.IsPositive() || !destinationAmount.IsPositive() || fee.IsNegative() {
		return TransferEffects{}, ErrInvalidTransfer
	}
	sourceMultiplier, err := source.Side.Multiplier()
	if err != nil {
		return TransferEffects{}, err
	}
	destinationMultiplier, err := destination.Side.Multiplier()
	if err != nil {
		return TransferEffects{}, err
	}
	feeEffect := decimal.Zero
	if fee.IsPositive() {
		feeEffect = fee.Mul(sourceMultiplier).Neg()
	}
	return TransferEffects{
		Source:      sourceAmount.Mul(sourceMultiplier).Neg(),
		Destination: destinationAmount.Mul(destinationMultiplier),
		FeeExpense:  feeEffect,
	}, nil
}

func NetWorthEffect(side AccountSide, naturalEffect decimal.Decimal) (decimal.Decimal, error) {
	multiplier, err := side.Multiplier()
	if err != nil {
		return decimal.Zero, err
	}
	return naturalEffect.Mul(multiplier), nil
}

type Split struct {
	ID     uuid.UUID
	Amount decimal.Decimal
}

func ValidateSplits(parent decimal.Decimal, splits []Split) error {
	if !parent.IsPositive() || len(splits) < 2 {
		return ErrSplitMismatch
	}
	total := decimal.Zero
	seen := make(map[uuid.UUID]struct{}, len(splits))
	for _, split := range splits {
		if split.ID == uuid.Nil || !split.Amount.IsPositive() {
			return ErrSplitMismatch
		}
		if _, exists := seen[split.ID]; exists {
			return ErrSplitMismatch
		}
		seen[split.ID] = struct{}{}
		total = total.Add(split.Amount)
	}
	if !total.Equal(parent) {
		return ErrSplitMismatch
	}
	return nil
}

type RolloverMode string

const (
	RolloverNone     RolloverMode = "none"
	RolloverPositive RolloverMode = "positive"
	RolloverFull     RolloverMode = "full"
)

func RolloverAmount(mode RolloverMode, priorRemaining decimal.Decimal) (decimal.Decimal, error) {
	switch mode {
	case RolloverNone:
		return decimal.Zero, nil
	case RolloverPositive:
		if priorRemaining.IsPositive() {
			return priorRemaining, nil
		}
		return decimal.Zero, nil
	case RolloverFull:
		return priorRemaining, nil
	default:
		return decimal.Zero, errors.New("invalid rollover mode")
	}
}

type BudgetSummary struct {
	EffectiveBudget decimal.Decimal
	Spent           decimal.Decimal
	Remaining       decimal.Decimal
	UsagePercent    *decimal.Decimal
}

func CalculateBudget(base, rolloverIn, grossExpenses, refunds decimal.Decimal) (BudgetSummary, error) {
	if base.IsNegative() || grossExpenses.IsNegative() || refunds.IsNegative() {
		return BudgetSummary{}, ErrInvalidAmount
	}
	effective := base.Add(rolloverIn)
	spent := grossExpenses.Sub(refunds)
	remaining := effective.Sub(spent)
	var usage *decimal.Decimal
	if !effective.IsZero() {
		value := spent.Div(effective).Mul(decimal.NewFromInt(100))
		usage = &value
	} else if spent.IsZero() {
		value := decimal.Zero
		usage = &value
	}
	return BudgetSummary{EffectiveBudget: effective, Spent: spent, Remaining: remaining, UsagePercent: usage}, nil
}

type SavingsSummary struct {
	NetExpenses decimal.Decimal
	Savings     decimal.Decimal
	RatePercent *decimal.Decimal
}

func CalculateSavings(income, grossExpenses, refunds decimal.Decimal) (SavingsSummary, error) {
	if income.IsNegative() || grossExpenses.IsNegative() || refunds.IsNegative() {
		return SavingsSummary{}, ErrInvalidAmount
	}
	netExpenses := grossExpenses.Sub(refunds)
	savings := income.Sub(netExpenses)
	var rate *decimal.Decimal
	if income.IsPositive() {
		value := savings.Div(income).Mul(decimal.NewFromInt(100))
		rate = &value
	}
	return SavingsSummary{NetExpenses: netExpenses, Savings: savings, RatePercent: rate}, nil
}

type ValuedBalance struct {
	Value decimal.Decimal
	Side  AccountSide
}

func CalculateNetWorth(balances []ValuedBalance) (decimal.Decimal, error) {
	total := decimal.Zero
	for _, balance := range balances {
		multiplier, err := balance.Side.Multiplier()
		if err != nil {
			return decimal.Zero, err
		}
		total = total.Add(balance.Value.Mul(multiplier))
	}
	return total, nil
}

type Allocation struct {
	ID     uuid.UUID
	Weight decimal.Decimal
}

func Allocate(amount decimal.Decimal, minorUnits int32, allocations []Allocation) (map[uuid.UUID]decimal.Decimal, error) {
	if amount.IsNegative() || minorUnits < 0 || minorUnits > 8 || len(allocations) == 0 {
		return nil, ErrInvalidAmount
	}
	totalWeight := decimal.Zero
	for _, allocation := range allocations {
		if allocation.ID == uuid.Nil || !allocation.Weight.IsPositive() {
			return nil, ErrInvalidAmount
		}
		totalWeight = totalWeight.Add(allocation.Weight)
	}
	type remainder struct {
		ID        uuid.UUID
		Remainder decimal.Decimal
	}
	result := make(map[uuid.UUID]decimal.Decimal, len(allocations))
	remainders := make([]remainder, 0, len(allocations))
	allocated := decimal.Zero
	unit := decimal.New(1, -minorUnits)
	for _, allocation := range allocations {
		raw := amount.Mul(allocation.Weight).Div(totalWeight)
		roundedDown := raw.Truncate(minorUnits)
		result[allocation.ID] = roundedDown
		allocated = allocated.Add(roundedDown)
		remainders = append(remainders, remainder{ID: allocation.ID, Remainder: raw.Sub(roundedDown)})
	}
	sort.Slice(remainders, func(i, j int) bool {
		if remainders[i].Remainder.Equal(remainders[j].Remainder) {
			return remainders[i].ID.String() < remainders[j].ID.String()
		}
		return remainders[i].Remainder.GreaterThan(remainders[j].Remainder)
	})
	remainingUnits := amount.Sub(allocated).Div(unit).IntPart()
	for i := int64(0); i < remainingUnits; i++ {
		entry := remainders[i%int64(len(remainders))]
		result[entry.ID] = result[entry.ID].Add(unit)
	}
	return result, nil
}
