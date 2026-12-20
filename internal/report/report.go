// Package report turns raw portfolio data into currency-converted figures
// that every front end (terminal UI, CLI, HTTP API) can present as is.
package report

import (
	"time"

	"github.com/shopspring/decimal"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
)

// Input is the raw data a report is built from.
type Input struct {
	Snapshot domain.Snapshot
	Rates    fx.Rates
	History  []history.Sample
}

// Money is an amount in a currency, serialized with the amount as a string.
type Money struct {
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency"`
}

// Report is a portfolio valued in one reporting currency.
type Report struct {
	Currency  string    `json:"currency"`
	FetchedAt time.Time `json:"fetched_at"`
	// RatesDate is the date of the exchange rates used; zero for the demo's fictional rates.
	RatesDate time.Time `json:"rates_date,omitzero"`
	// Total is nil when no account total could be converted.
	Total *decimal.Decimal `json:"total"`
	// Partial is true when a broker failed or only some account totals were converted.
	Partial    bool           `json:"partial"`
	Failures   []Failure      `json:"failures"`
	Unrealized Unrealized     `json:"unrealized_pl"`
	Accounts   []Account      `json:"accounts"`
	History    []HistoryPoint `json:"history,omitempty"`
}

// Failure names a broker whose accounts are missing from the report.
type Failure struct {
	Broker string `json:"broker"`
	Error  string `json:"error"`
}

// Unrealized sums the converted unrealized P/L of stock and ETF positions.
type Unrealized struct {
	Amount decimal.Decimal `json:"amount"`
	// Positions counts stock and ETF positions; Available counts those included in Amount.
	Positions int `json:"positions"`
	Available int `json:"available"`
}

// Partial reports whether some equity positions are missing from Amount.
func (u Unrealized) Partial() bool { return u.Available != u.Positions }

type Account struct {
	Broker string `json:"broker"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	// Total is the broker-reported value; Value is Total in the reporting currency, nil without a rate.
	Total     *Money     `json:"total"`
	Value     *Money     `json:"value"`
	Positions []Position `json:"positions,omitempty"`
}

type Position struct {
	InstrumentID string          `json:"instrument_id"`
	Symbol       string          `json:"symbol"`
	Quantity     decimal.Decimal `json:"quantity"`
	Equity       bool            `json:"equity"`
	// Price and UnrealizedPL are native; the *Value fields are converted and nil without a rate.
	Price             *Money `json:"price"`
	PriceValue        *Money `json:"price_value"`
	AveragePrice      *Money `json:"average_price"`
	AveragePriceValue *Money `json:"average_price_value"`
	UnrealizedPL      *Money `json:"unrealized_pl"`
	UnrealizedPLValue *Money `json:"unrealized_pl_value"`
	// Direction compares the native price with the latest earlier saved quote: 1 up, -1 down, 0 unknown or flat.
	Direction int `json:"direction"`
}

// HistoryPoint is a saved snapshot; Value is nil when it has no value in the reporting currency.
type HistoryPoint struct {
	At    time.Time        `json:"at"`
	Value *decimal.Decimal `json:"value"`
}

// Build values the input in currency.
func Build(in Input, currency string) Report {
	r := Report{Currency: currency, FetchedAt: in.Snapshot.FetchedAt, RatesDate: in.Rates.Date, Failures: []Failure{}}
	for _, failure := range in.Snapshot.Failures {
		r.Failures = append(r.Failures, Failure{Broker: failure.Broker, Error: failure.Err.Error()})
	}
	for _, sample := range in.History {
		point := HistoryPoint{At: sample.At}
		if value, ok := sample.Value(currency); ok {
			point.Value = &value
		}
		r.History = append(r.History, point)
	}

	previous := previousQuotes(in.History, in.Snapshot.FetchedAt)
	var total decimal.Decimal
	available := 0
	for _, account := range in.Snapshot.Accounts {
		a := Account{
			Broker: account.Broker, ID: account.Account.ID, Name: account.Account.Name,
			Total: money(account.Total), Value: money(in.Rates.Convert(account.Total, currency)),
		}
		if a.Value != nil {
			total = total.Add(a.Value.Amount)
			available++
		}
		for _, position := range account.Positions {
			p := Position{
				InstrumentID: position.InstrumentID, Symbol: position.Symbol,
				Quantity: position.Quantity, Equity: position.Equity,
				Price: money(position.Price), PriceValue: money(in.Rates.Convert(position.Price, currency)),
				AveragePrice:      money(position.AveragePrice),
				AveragePriceValue: money(in.Rates.Convert(position.AveragePrice, currency)),
			}
			if position.Equity {
				r.Unrealized.Positions++
				p.UnrealizedPL = money(position.UnrealizedPL)
				p.UnrealizedPLValue = money(in.Rates.Convert(position.UnrealizedPL, currency))
				if p.UnrealizedPLValue != nil {
					r.Unrealized.Amount = r.Unrealized.Amount.Add(p.UnrealizedPLValue.Amount)
					r.Unrealized.Available++
				}
				p.Direction = previous.direction(account, position)
			}
			a.Positions = append(a.Positions, p)
		}
		r.Accounts = append(r.Accounts, a)
	}
	if available > 0 {
		r.Total = &total
		r.Partial = available < len(in.Snapshot.Accounts) || len(r.Failures) > 0
	}
	return r
}

func money(value *domain.Money) *Money {
	if value == nil {
		return nil
	}
	return &Money{Amount: value.Amount, Currency: value.Currency}
}

type priorQuotes map[[2]string]decimal.Decimal

func previousQuotes(samples []history.Sample, before time.Time) priorQuotes {
	previous := make(priorQuotes)
	for _, sample := range samples {
		if !sample.At.Before(before) {
			continue
		}
		for _, quote := range sample.Quotes {
			if quote.Price.Amount.IsPositive() {
				previous[[2]string{quote.Key, quote.Price.Currency}] = quote.Price.Amount
			}
		}
	}
	return previous
}

func (q priorQuotes) direction(account domain.AccountPortfolio, position domain.Position) int {
	price := position.Price
	if price == nil || price.Amount.IsNegative() || position.InstrumentID == "" {
		return 0
	}
	prior, ok := q[[2]string{history.QuoteKey(account, position), price.Currency}]
	if !ok {
		return 0
	}
	return price.Amount.Cmp(prior)
}
