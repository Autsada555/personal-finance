package portfolio

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/srkcp/personal-finance/apps/api/internal/finance"
)

var ErrNotFound = errors.New("portfolio record not found")

type Security struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"-"`
	Symbol    string    `json:"symbol"`
	Name      string    `json:"name"`
	AssetType string    `json:"asset_type"`
	Currency  string    `json:"currency_code"`
	CreatedAt time.Time `json:"created_at"`
}
type Event struct {
	ID          uuid.UUID  `json:"id"`
	UserID      uuid.UUID  `json:"-"`
	AccountID   uuid.UUID  `json:"account_id"`
	SecurityID  *uuid.UUID `json:"security_id,omitempty"`
	Type        string     `json:"event_type"`
	Quantity    *string    `json:"quantity,omitempty"`
	UnitPrice   *string    `json:"unit_price,omitempty"`
	GrossAmount *string    `json:"gross_amount,omitempty"`
	Fees        string     `json:"fees"`
	TaxWithheld string     `json:"tax_withheld"`
	Currency    string     `json:"currency_code"`
	Date        string     `json:"transaction_date"`
	CreatedAt   time.Time  `json:"created_at"`
}
type Price struct {
	ID         uuid.UUID `json:"id"`
	SecurityID uuid.UUID `json:"security_id"`
	UserID     uuid.UUID `json:"-"`
	Price      string    `json:"price"`
	Currency   string    `json:"currency_code"`
	PriceAt    time.Time `json:"price_timestamp"`
	Source     string    `json:"source"`
}
type Holding struct {
	SecurityID     uuid.UUID  `json:"security_id"`
	Symbol         string     `json:"symbol"`
	Name           string     `json:"name"`
	Quantity       string     `json:"quantity"`
	CostBasis      string     `json:"cost_basis"`
	AverageCost    string     `json:"average_cost"`
	Currency       string     `json:"currency_code"`
	RealizedGain   string     `json:"realized_gain"`
	CurrentPrice   *string    `json:"current_price,omitempty"`
	CurrentValue   *string    `json:"current_value,omitempty"`
	PriceTimestamp *time.Time `json:"price_timestamp,omitempty"`
	PriceSource    string     `json:"price_source,omitempty"`
}

type Store interface {
	OwnsInvestmentAccount(context.Context, uuid.UUID, uuid.UUID) (bool, error)
	CreateSecurity(context.Context, Security) error
	GetSecurity(context.Context, uuid.UUID, uuid.UUID) (Security, error)
	ListSecurities(context.Context, uuid.UUID) ([]Security, error)
	CreateEvent(context.Context, Event) error
	ListEvents(context.Context, uuid.UUID, *uuid.UUID) ([]Event, error)
	ListAccountSecurityEvents(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]Event, error)
	UpsertPrice(context.Context, Price) error
	LatestPrices(context.Context, uuid.UUID) (map[uuid.UUID]Price, error)
}
type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) Service { return Service{store: store, now: time.Now} }

type SecurityInput struct {
	Symbol    string `json:"symbol"`
	Name      string `json:"name"`
	AssetType string `json:"asset_type"`
	Currency  string `json:"currency_code"`
}

func (s Service) CreateSecurity(ctx context.Context, userID uuid.UUID, in SecurityInput) (Security, error) {
	in.Symbol = strings.ToUpper(strings.TrimSpace(in.Symbol))
	in.Name = strings.TrimSpace(in.Name)
	if in.Symbol == "" || len(in.Symbol) > 32 || in.Name == "" || len(in.Name) > 160 {
		return Security{}, errors.New("security symbol or name is invalid")
	}
	if !oneOf(in.AssetType, "stock", "etf", "fund", "bond", "crypto", "gold", "cash", "other") {
		return Security{}, errors.New("asset type is invalid")
	}
	if _, err := finance.ParseMoney("1", in.Currency, false); err != nil {
		return Security{}, err
	}
	item := Security{ID: uuid.New(), UserID: userID, Symbol: in.Symbol, Name: in.Name, AssetType: in.AssetType, Currency: strings.ToUpper(in.Currency), CreatedAt: s.now().UTC()}
	if err := s.store.CreateSecurity(ctx, item); err != nil {
		return Security{}, err
	}
	return item, nil
}
func (s Service) ListSecurities(ctx context.Context, userID uuid.UUID) ([]Security, error) {
	return s.store.ListSecurities(ctx, userID)
}

type EventInput struct {
	AccountID   string `json:"account_id"`
	SecurityID  string `json:"security_id"`
	Type        string `json:"event_type"`
	Quantity    string `json:"quantity"`
	UnitPrice   string `json:"unit_price"`
	GrossAmount string `json:"gross_amount"`
	Fees        string `json:"fees"`
	TaxWithheld string `json:"tax_withheld"`
	Currency    string `json:"currency_code"`
	Date        string `json:"transaction_date"`
}

func (s Service) CreateEvent(ctx context.Context, userID uuid.UUID, in EventInput) (Event, error) {
	accountID, err := uuid.Parse(in.AccountID)
	if err != nil {
		return Event{}, ErrNotFound
	}
	owned, err := s.store.OwnsInvestmentAccount(ctx, userID, accountID)
	if err != nil {
		return Event{}, err
	}
	if !owned {
		return Event{}, ErrNotFound
	}
	if _, err := time.Parse("2006-01-02", in.Date); err != nil {
		return Event{}, errors.New("transaction date must use YYYY-MM-DD")
	}
	if !oneOf(in.Type, "buy", "sell", "dividend", "interest", "fee", "deposit", "withdrawal", "split_adjustment") {
		return Event{}, errors.New("investment event type is invalid")
	}
	if in.Fees == "" {
		in.Fees = "0"
	}
	if in.TaxWithheld == "" {
		in.TaxWithheld = "0"
	}
	if err := nonNegativeMoney(in.Fees, in.Currency); err != nil {
		return Event{}, err
	}
	if err := nonNegativeMoney(in.TaxWithheld, in.Currency); err != nil {
		return Event{}, err
	}
	item := Event{ID: uuid.New(), UserID: userID, AccountID: accountID, Type: in.Type, Fees: in.Fees, TaxWithheld: in.TaxWithheld, Currency: strings.ToUpper(in.Currency), Date: in.Date, CreatedAt: s.now().UTC()}
	if in.SecurityID != "" {
		securityID, err := uuid.Parse(in.SecurityID)
		if err != nil {
			return Event{}, ErrNotFound
		}
		security, err := s.store.GetSecurity(ctx, userID, securityID)
		if err != nil {
			return Event{}, err
		}
		if security.Currency != item.Currency {
			return Event{}, errors.New("event currency must match security currency")
		}
		item.SecurityID = &securityID
	}
	switch in.Type {
	case "buy", "sell":
		if item.SecurityID == nil {
			return Event{}, errors.New("buy and sell require a security")
		}
		quantity, err := positiveDecimal(in.Quantity)
		if err != nil {
			return Event{}, err
		}
		price, err := nonNegativeDecimal(in.UnitPrice)
		if err != nil {
			return Event{}, err
		}
		gross := quantity.Mul(price)
		if err := nonNegativeMoney(gross.String(), in.Currency); err != nil {
			return Event{}, err
		}
		q, p, g := quantity.String(), price.String(), gross.String()
		item.Quantity = &q
		item.UnitPrice = &p
		item.GrossAmount = &g
		if in.Type == "sell" {
			events, err := s.store.ListAccountSecurityEvents(ctx, userID, accountID, *item.SecurityID)
			if err != nil {
				return Event{}, err
			}
			holding, err := calculateHolding(Security{ID: *item.SecurityID, Currency: item.Currency}, events, nil)
			if err != nil {
				return Event{}, err
			}
			available, _ := decimal.NewFromString(holding.Quantity)
			if quantity.GreaterThan(available) {
				return Event{}, errors.New("sale quantity exceeds available holdings in this account")
			}
		}
	case "dividend":
		if item.SecurityID == nil {
			return Event{}, errors.New("dividend requires a security")
		}
		gross, err := positiveMoney(in.GrossAmount, in.Currency)
		if err != nil {
			return Event{}, err
		}
		tax, _ := decimal.NewFromString(in.TaxWithheld)
		fees, _ := decimal.NewFromString(in.Fees)
		if _, err := finance.CalculateDividend(gross, tax, fees); err != nil {
			return Event{}, err
		}
		g := gross.String()
		item.GrossAmount = &g
	case "split_adjustment":
		if item.SecurityID == nil {
			return Event{}, errors.New("split adjustment requires a security")
		}
		factor, err := positiveDecimal(in.Quantity)
		if err != nil {
			return Event{}, err
		}
		q := factor.String()
		item.Quantity = &q
	default:
		gross, err := positiveMoney(in.GrossAmount, in.Currency)
		if err != nil {
			return Event{}, err
		}
		g := gross.String()
		item.GrossAmount = &g
	}
	if err := s.store.CreateEvent(ctx, item); err != nil {
		return Event{}, err
	}
	return item, nil
}

type PriceInput struct {
	Price          string `json:"price"`
	Currency       string `json:"currency_code"`
	PriceTimestamp string `json:"price_timestamp"`
}

func (s Service) SetManualPrice(ctx context.Context, userID uuid.UUID, securityRaw string, in PriceInput) (Price, error) {
	securityID, err := uuid.Parse(securityRaw)
	if err != nil {
		return Price{}, ErrNotFound
	}
	security, err := s.store.GetSecurity(ctx, userID, securityID)
	if err != nil {
		return Price{}, err
	}
	if security.Currency != strings.ToUpper(in.Currency) {
		return Price{}, errors.New("price currency must match security currency")
	}
	value, err := positiveMoney(in.Price, in.Currency)
	if err != nil {
		return Price{}, err
	}
	at, err := time.Parse(time.RFC3339, in.PriceTimestamp)
	if err != nil {
		return Price{}, errors.New("price timestamp must use RFC3339")
	}
	item := Price{ID: uuid.New(), SecurityID: securityID, UserID: userID, Price: value.String(), Currency: security.Currency, PriceAt: at.UTC(), Source: "manual"}
	if err := s.store.UpsertPrice(ctx, item); err != nil {
		return Price{}, err
	}
	return item, nil
}

func (s Service) Holdings(ctx context.Context, userID uuid.UUID) ([]Holding, error) {
	securities, err := s.store.ListSecurities(ctx, userID)
	if err != nil {
		return nil, err
	}
	events, err := s.store.ListEvents(ctx, userID, nil)
	if err != nil {
		return nil, err
	}
	prices, err := s.store.LatestPrices(ctx, userID)
	if err != nil {
		return nil, err
	}
	bySecurity := map[uuid.UUID][]Event{}
	for _, event := range events {
		if event.SecurityID != nil {
			bySecurity[*event.SecurityID] = append(bySecurity[*event.SecurityID], event)
		}
	}
	result := []Holding{}
	for _, security := range securities {
		price := prices[security.ID]
		var latest *Price
		if price.ID != uuid.Nil {
			latest = &price
		}
		holding, err := calculateHolding(security, bySecurity[security.ID], latest)
		if err != nil {
			return nil, err
		}
		quantity, _ := decimal.NewFromString(holding.Quantity)
		if quantity.IsPositive() {
			result = append(result, holding)
		}
	}
	return result, nil
}

func calculateHolding(security Security, events []Event, price *Price) (Holding, error) {
	lots := []finance.Lot{}
	realized := decimal.Zero
	for _, event := range events {
		switch event.Type {
		case "buy":
			q, _ := decimal.NewFromString(*event.Quantity)
			gross, _ := decimal.NewFromString(*event.GrossAmount)
			fees, _ := decimal.NewFromString(event.Fees)
			lots = append(lots, finance.Lot{ID: event.ID, Quantity: q, TotalCost: gross.Add(fees)})
		case "sell":
			q, _ := decimal.NewFromString(*event.Quantity)
			unit, _ := decimal.NewFromString(*event.UnitPrice)
			fees, _ := decimal.NewFromString(event.Fees)
			sale, err := finance.SellFIFO(lots, q, unit, fees)
			if err != nil {
				return Holding{}, err
			}
			lots = sale.RemainingLots
			realized = realized.Add(sale.RealizedGain)
		case "split_adjustment":
			factor, _ := decimal.NewFromString(*event.Quantity)
			for index := range lots {
				lots[index].Quantity = lots[index].Quantity.Mul(factor)
			}
		}
	}
	quantity, cost := decimal.Zero, decimal.Zero
	for _, lot := range lots {
		quantity = quantity.Add(lot.Quantity)
		cost = cost.Add(lot.TotalCost)
	}
	average := decimal.Zero
	if quantity.IsPositive() {
		average = cost.Div(quantity)
	}
	holding := Holding{SecurityID: security.ID, Symbol: security.Symbol, Name: security.Name, Quantity: quantity.String(), CostBasis: cost.String(), AverageCost: average.String(), Currency: security.Currency, RealizedGain: realized.String()}
	if price != nil {
		value, _ := decimal.NewFromString(price.Price)
		current := quantity.Mul(value).String()
		holding.CurrentPrice = &price.Price
		holding.CurrentValue = &current
		holding.PriceTimestamp = &price.PriceAt
		holding.PriceSource = price.Source
	}
	return holding, nil
}

func positiveDecimal(raw string) (decimal.Decimal, error) {
	value, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || !value.IsPositive() {
		return decimal.Zero, finance.ErrInvalidAmount
	}
	return value, nil
}
func nonNegativeDecimal(raw string) (decimal.Decimal, error) {
	value, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || value.IsNegative() {
		return decimal.Zero, finance.ErrInvalidAmount
	}
	return value, nil
}
func positiveMoney(raw, currency string) (decimal.Decimal, error) {
	value, err := finance.ParseMoney(raw, currency, false)
	return value.Amount, err
}
func nonNegativeMoney(raw, currency string) error {
	value, err := nonNegativeDecimal(raw)
	if err != nil {
		return err
	}
	if value.IsZero() {
		_, err = finance.ParseMoney("1", currency, false)
		return err
	}
	_, err = finance.ParseMoney(raw, currency, false)
	return err
}
func oneOf(value string, allowed ...string) bool {
	for _, candidate := range allowed {
		if value == candidate {
			return true
		}
	}
	return false
}
