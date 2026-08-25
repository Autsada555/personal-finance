package reports

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/srkcp/personal-finance/apps/api/internal/finance"
)

type AccountTotals struct {
	Currency      string
	Assets        decimal.Decimal
	Liabilities   decimal.Decimal
	CashAvailable decimal.Decimal
}

type FlowTotals struct {
	Currency     string
	Income       decimal.Decimal
	GrossExpense decimal.Decimal
	Refunds      decimal.Decimal
}

type Store interface {
	AccountTotals(context.Context, uuid.UUID, time.Time) ([]AccountTotals, error)
	FlowTotals(context.Context, uuid.UUID, time.Time, time.Time) ([]FlowTotals, error)
}

type CurrencySummary struct {
	Currency       string  `json:"currency_code"`
	TotalAssets    string  `json:"total_assets"`
	TotalLiability string  `json:"total_liabilities"`
	NetWorth       string  `json:"net_worth"`
	CashAvailable  string  `json:"cash_available"`
	Income         string  `json:"income"`
	GrossExpenses  string  `json:"gross_expenses"`
	Refunds        string  `json:"refunds"`
	NetExpenses    string  `json:"net_expenses"`
	Savings        string  `json:"savings"`
	SavingsRate    *string `json:"savings_rate_percent"`
}

type Dashboard struct {
	PeriodStart string            `json:"period_start"`
	PeriodEnd   string            `json:"period_end"`
	Currencies  []CurrencySummary `json:"currencies"`
}

type Service struct{ store Store }

func NewService(store Store) Service { return Service{store: store} }

func (s Service) Dashboard(ctx context.Context, userID uuid.UUID, asOf time.Time) (Dashboard, error) {
	if userID == uuid.Nil || asOf.IsZero() {
		return Dashboard{}, errors.New("dashboard input is invalid")
	}
	periodStart := time.Date(asOf.Year(), asOf.Month(), 1, 0, 0, 0, 0, asOf.Location())
	periodEnd := periodStart.AddDate(0, 1, 0)
	accounts, err := s.store.AccountTotals(ctx, userID, asOf)
	if err != nil {
		return Dashboard{}, err
	}
	flows, err := s.store.FlowTotals(ctx, userID, periodStart, periodEnd)
	if err != nil {
		return Dashboard{}, err
	}
	type aggregate struct{ assets, liabilities, cash, income, expenses, refunds decimal.Decimal }
	byCurrency := map[string]aggregate{}
	for _, item := range accounts {
		value := byCurrency[item.Currency]
		value.assets = value.assets.Add(item.Assets)
		value.liabilities = value.liabilities.Add(item.Liabilities)
		value.cash = value.cash.Add(item.CashAvailable)
		byCurrency[item.Currency] = value
	}
	for _, item := range flows {
		value := byCurrency[item.Currency]
		value.income = value.income.Add(item.Income)
		value.expenses = value.expenses.Add(item.GrossExpense)
		value.refunds = value.refunds.Add(item.Refunds)
		byCurrency[item.Currency] = value
	}
	currencies := make([]string, 0, len(byCurrency))
	for currency := range byCurrency {
		currencies = append(currencies, currency)
	}
	sort.Strings(currencies)
	result := Dashboard{PeriodStart: periodStart.Format("2006-01-02"), PeriodEnd: periodEnd.AddDate(0, 0, -1).Format("2006-01-02"), Currencies: make([]CurrencySummary, 0, len(currencies))}
	for _, currency := range currencies {
		value := byCurrency[currency]
		savings, err := finance.CalculateSavings(value.income, value.expenses, value.refunds)
		if err != nil {
			return Dashboard{}, err
		}
		var rate *string
		if savings.RatePercent != nil {
			formatted := savings.RatePercent.String()
			rate = &formatted
		}
		result.Currencies = append(result.Currencies, CurrencySummary{
			Currency: currency, TotalAssets: value.assets.String(), TotalLiability: value.liabilities.String(),
			NetWorth: value.assets.Sub(value.liabilities).String(), CashAvailable: value.cash.String(), Income: value.income.String(),
			GrossExpenses: value.expenses.String(), Refunds: value.refunds.String(), NetExpenses: savings.NetExpenses.String(), Savings: savings.Savings.String(), SavingsRate: rate,
		})
	}
	return result, nil
}
