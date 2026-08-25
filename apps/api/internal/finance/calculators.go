package finance

import (
	"errors"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type AmortizationRow struct {
	PaymentNumber    int
	Payment          decimal.Decimal
	Principal        decimal.Decimal
	Interest         decimal.Decimal
	RemainingBalance decimal.Decimal
}

func Amortize(principal, annualRate decimal.Decimal, periods, periodsPerYear int, scale int32) ([]AmortizationRow, error) {
	if !principal.IsPositive() || annualRate.IsNegative() || periods <= 0 || periodsPerYear <= 0 || scale < 0 || scale > 8 {
		return nil, ErrInvalidAmount
	}
	periodicRate := annualRate.Div(decimal.NewFromInt(int64(periodsPerYear)))
	payment := decimal.Zero
	if periodicRate.IsZero() {
		payment = principal.Div(decimal.NewFromInt(int64(periods)))
	} else {
		factor := pow(decimal.NewFromInt(1).Add(periodicRate), periods)
		payment = principal.Mul(periodicRate).Mul(factor).Div(factor.Sub(decimal.NewFromInt(1)))
	}
	payment = payment.RoundBank(scale)
	rows := make([]AmortizationRow, 0, periods)
	balance := principal
	for number := 1; number <= periods; number++ {
		interest := balance.Mul(periodicRate).RoundBank(scale)
		currentPayment := payment
		principalComponent := currentPayment.Sub(interest)
		if number == periods || principalComponent.GreaterThan(balance) {
			principalComponent = balance
			currentPayment = principalComponent.Add(interest)
		}
		balance = balance.Sub(principalComponent)
		if balance.Abs().LessThan(decimal.New(1, -scale)) {
			balance = decimal.Zero
		}
		rows = append(rows, AmortizationRow{
			PaymentNumber: number, Payment: currentPayment, Principal: principalComponent,
			Interest: interest, RemainingBalance: balance,
		})
	}
	if !balance.IsZero() {
		return nil, errors.New("amortization did not close at zero")
	}
	return rows, nil
}

func pow(base decimal.Decimal, exponent int) decimal.Decimal {
	result := decimal.NewFromInt(1)
	for i := 0; i < exponent; i++ {
		result = result.Mul(base)
	}
	return result
}

type Lot struct {
	ID        uuid.UUID
	Quantity  decimal.Decimal
	TotalCost decimal.Decimal
}

type FIFOSaleResult struct {
	RemainingLots []Lot
	CostBasisSold decimal.Decimal
	NetProceeds   decimal.Decimal
	RealizedGain  decimal.Decimal
}

func SellFIFO(lots []Lot, quantity, unitPrice, fee decimal.Decimal) (FIFOSaleResult, error) {
	if !quantity.IsPositive() || unitPrice.IsNegative() || fee.IsNegative() {
		return FIFOSaleResult{}, ErrInvalidAmount
	}
	available := decimal.Zero
	for _, lot := range lots {
		if lot.ID == uuid.Nil || !lot.Quantity.IsPositive() || lot.TotalCost.IsNegative() {
			return FIFOSaleResult{}, ErrInvalidAmount
		}
		available = available.Add(lot.Quantity)
	}
	if quantity.GreaterThan(available) {
		return FIFOSaleResult{}, errors.New("sale quantity exceeds available holdings")
	}
	remainingToSell := quantity
	remainingLots := make([]Lot, 0, len(lots))
	costBasis := decimal.Zero
	for _, lot := range lots {
		if remainingToSell.IsZero() {
			remainingLots = append(remainingLots, lot)
			continue
		}
		consume := decimal.Min(remainingToSell, lot.Quantity)
		unitCost := lot.TotalCost.Div(lot.Quantity)
		consumedCost := unitCost.Mul(consume)
		costBasis = costBasis.Add(consumedCost)
		remainingQuantity := lot.Quantity.Sub(consume)
		if remainingQuantity.IsPositive() {
			remainingLots = append(remainingLots, Lot{
				ID: lot.ID, Quantity: remainingQuantity,
				TotalCost: lot.TotalCost.Sub(consumedCost),
			})
		}
		remainingToSell = remainingToSell.Sub(consume)
	}
	netProceeds := quantity.Mul(unitPrice).Sub(fee)
	return FIFOSaleResult{
		RemainingLots: remainingLots,
		CostBasisSold: costBasis,
		NetProceeds:   netProceeds,
		RealizedGain:  netProceeds.Sub(costBasis),
	}, nil
}

type DividendSummary struct {
	Gross decimal.Decimal
	Tax   decimal.Decimal
	Fees  decimal.Decimal
	Net   decimal.Decimal
}

func CalculateDividend(gross, tax, fees decimal.Decimal) (DividendSummary, error) {
	if gross.IsNegative() || tax.IsNegative() || fees.IsNegative() || tax.Add(fees).GreaterThan(gross) {
		return DividendSummary{}, ErrInvalidAmount
	}
	return DividendSummary{Gross: gross, Tax: tax, Fees: fees, Net: gross.Sub(tax).Sub(fees)}, nil
}
