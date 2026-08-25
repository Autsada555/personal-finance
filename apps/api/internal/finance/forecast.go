package finance

import (
	"errors"
	"sort"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type SpendingForecast struct {
	Spent              decimal.Decimal
	Projected          decimal.Decimal
	Budget             decimal.Decimal
	ExpectedOverBudget decimal.Decimal
	ElapsedDays        int
	TotalDays          int
}

func ProjectSpending(spent, budget decimal.Decimal, elapsedDays, totalDays int) (*SpendingForecast, error) {
	if spent.IsNegative() || budget.IsNegative() || elapsedDays < 0 || totalDays <= 0 || elapsedDays > totalDays {
		return nil, ErrInvalidAmount
	}
	if elapsedDays == 0 {
		return nil, nil
	}
	projected := spent.Div(decimal.NewFromInt(int64(elapsedDays))).Mul(decimal.NewFromInt(int64(totalDays)))
	over := decimal.Max(projected.Sub(budget), decimal.Zero)
	return &SpendingForecast{Spent: spent, Projected: projected, Budget: budget, ExpectedOverBudget: over, ElapsedDays: elapsedDays, TotalDays: totalDays}, nil
}

func EmergencyFundTarget(essentialMonthlyExpenses decimal.Decimal, targetMonths int) (decimal.Decimal, error) {
	if essentialMonthlyExpenses.IsNegative() || targetMonths <= 0 || targetMonths > 120 {
		return decimal.Zero, ErrInvalidAmount
	}
	return essentialMonthlyExpenses.Mul(decimal.NewFromInt(int64(targetMonths))), nil
}

func AnnualizedSubscription(amount decimal.Decimal, cycle string) (decimal.Decimal, error) {
	if amount.IsNegative() {
		return decimal.Zero, ErrInvalidAmount
	}
	multipliers := map[string]decimal.Decimal{"weekly": decimal.RequireFromString("52.142857142857142857"), "monthly": decimal.NewFromInt(12), "quarterly": decimal.NewFromInt(4), "annual": decimal.NewFromInt(1)}
	multiplier, ok := multipliers[cycle]
	if !ok {
		return decimal.Zero, errors.New("unsupported billing cycle")
	}
	return amount.Mul(multiplier), nil
}

type PayoffStrategy string

const (
	PayoffSnowball  PayoffStrategy = "snowball"
	PayoffAvalanche PayoffStrategy = "avalanche"
	PayoffCustom    PayoffStrategy = "custom"
)

type DebtSimulationInput struct {
	ID             uuid.UUID
	Name           string
	Balance        decimal.Decimal
	AnnualRate     decimal.Decimal
	MinimumPayment decimal.Decimal
	CustomPriority int
}
type DebtSimulationPayment struct {
	DebtID         uuid.UUID
	OpeningBalance decimal.Decimal
	Interest       decimal.Decimal
	Payment        decimal.Decimal
	Principal      decimal.Decimal
	ClosingBalance decimal.Decimal
}
type DebtSimulationMonth struct {
	Month            int
	Payments         []DebtSimulationPayment
	TotalInterest    decimal.Decimal
	TotalPayment     decimal.Decimal
	RemainingBalance decimal.Decimal
}
type DebtSimulation struct {
	Strategy      PayoffStrategy
	Months        []DebtSimulationMonth
	TotalInterest decimal.Decimal
	TotalPaid     decimal.Decimal
}

func SimulateDebtPayoff(input []DebtSimulationInput, extraPayment decimal.Decimal, strategy PayoffStrategy, scale int32) (DebtSimulation, error) {
	if len(input) == 0 || extraPayment.IsNegative() || scale < 0 || scale > 8 || !oneOfStrategy(strategy) {
		return DebtSimulation{}, ErrInvalidAmount
	}
	debts := append([]DebtSimulationInput(nil), input...)
	for _, debt := range debts {
		if debt.ID == uuid.Nil || debt.Balance.IsNegative() || debt.AnnualRate.IsNegative() || debt.MinimumPayment.IsNegative() {
			return DebtSimulation{}, ErrInvalidAmount
		}
	}
	order := make([]int, len(debts))
	for index := range order {
		order[index] = index
	}
	sort.SliceStable(order, func(i, j int) bool {
		left, right := debts[order[i]], debts[order[j]]
		switch strategy {
		case PayoffSnowball:
			if left.Balance.Equal(right.Balance) {
				return left.ID.String() < right.ID.String()
			}
			return left.Balance.LessThan(right.Balance)
		case PayoffAvalanche:
			if left.AnnualRate.Equal(right.AnnualRate) {
				return left.ID.String() < right.ID.String()
			}
			return left.AnnualRate.GreaterThan(right.AnnualRate)
		default:
			if left.CustomPriority == right.CustomPriority {
				return left.ID.String() < right.ID.String()
			}
			return left.CustomPriority < right.CustomPriority
		}
	})
	result := DebtSimulation{Strategy: strategy, Months: []DebtSimulationMonth{}}
	for month := 1; month <= 1200; month++ {
		remainingBefore := decimal.Zero
		for _, debt := range debts {
			remainingBefore = remainingBefore.Add(debt.Balance)
		}
		if remainingBefore.IsZero() {
			return result, nil
		}
		budget := extraPayment
		for _, debt := range debts {
			budget = budget.Add(debt.MinimumPayment)
		}
		payments := make([]DebtSimulationPayment, len(debts))
		for index := range debts {
			opening := debts[index].Balance
			interest := opening.Mul(debts[index].AnnualRate).Div(decimal.NewFromInt(12)).RoundBank(scale)
			debts[index].Balance = opening.Add(interest)
			planned := decimal.Min(debts[index].MinimumPayment, debts[index].Balance)
			budget = budget.Sub(planned)
			principal := decimal.Max(planned.Sub(interest), decimal.Zero)
			payments[index] = DebtSimulationPayment{DebtID: debts[index].ID, OpeningBalance: opening, Interest: interest, Payment: planned, Principal: principal, ClosingBalance: debts[index].Balance.Sub(planned)}
			debts[index].Balance = payments[index].ClosingBalance
		}
		for _, index := range order {
			if !budget.IsPositive() {
				break
			}
			additional := decimal.Min(budget, debts[index].Balance)
			debts[index].Balance = debts[index].Balance.Sub(additional)
			payments[index].Payment = payments[index].Payment.Add(additional)
			payments[index].Principal = payments[index].Principal.Add(additional)
			payments[index].ClosingBalance = debts[index].Balance
			budget = budget.Sub(additional)
		}
		row := DebtSimulationMonth{Month: month, Payments: payments}
		for _, payment := range payments {
			row.TotalInterest = row.TotalInterest.Add(payment.Interest)
			row.TotalPayment = row.TotalPayment.Add(payment.Payment)
			row.RemainingBalance = row.RemainingBalance.Add(payment.ClosingBalance)
		}
		result.TotalInterest = result.TotalInterest.Add(row.TotalInterest)
		result.TotalPaid = result.TotalPaid.Add(row.TotalPayment)
		result.Months = append(result.Months, row)
	}
	return DebtSimulation{}, errors.New("debt payoff simulation did not converge within 1200 months")
}
func oneOfStrategy(value PayoffStrategy) bool {
	return value == PayoffSnowball || value == PayoffAvalanche || value == PayoffCustom
}
