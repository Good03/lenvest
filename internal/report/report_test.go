package report

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
)

func usd(amount int64) *domain.Money {
	return &domain.Money{Amount: decimal.NewFromInt(amount), Currency: "USD"}
}

func TestBuildConvertsTotalsGainsAndPriceDirection(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	rates := fx.Rates{RublesPerUnit: map[string]decimal.Decimal{
		"RUB": decimal.NewFromInt(1), "USD": decimal.NewFromInt(80), "EUR": decimal.NewFromInt(100),
	}}
	account := domain.AccountPortfolio{Broker: "Test", Account: domain.Account{ID: "one", Name: "Main"}}
	up := domain.Position{InstrumentID: "up", Symbol: "UP", Equity: true, Quantity: decimal.NewFromInt(2), Price: usd(90), UnrealizedPL: usd(25)}
	down := domain.Position{InstrumentID: "down", Symbol: "DOWN", Equity: true, Price: usd(110), UnrealizedPL: usd(-50)}
	odd := domain.Position{InstrumentID: "odd", Symbol: "ODD", Equity: true, Price: &domain.Money{Amount: decimal.NewFromInt(1), Currency: "XYZ"},
		UnrealizedPL: &domain.Money{Amount: decimal.NewFromInt(5), Currency: "XYZ"}}
	bond := domain.Position{InstrumentID: "bond", Symbol: "BOND", Price: usd(100)}
	account.Portfolio = domain.Portfolio{Total: usd(1000), Positions: []domain.Position{up, down, odd, bond}}
	unknown := domain.AccountPortfolio{Broker: "Other", Portfolio: domain.Portfolio{Total: &domain.Money{Amount: decimal.NewFromInt(7), Currency: "XYZ"}}}

	in := Input{
		Snapshot: domain.Snapshot{FetchedAt: now, Accounts: []domain.AccountPortfolio{account, unknown}},
		Rates:    rates,
		History: []history.Sample{
			{At: now.Add(-time.Hour), Rates: rates, Totals: []domain.Money{*usd(900)}, Quotes: []history.Quote{
				{Key: history.QuoteKey(account, up), Price: *usd(80)},
				{Key: history.QuoteKey(account, down), Price: *usd(120)},
			}},
			{At: now, Rates: rates, Totals: []domain.Money{{Amount: decimal.NewFromInt(1), Currency: "XYZ"}}},
		},
	}
	r := Build(in, "EUR")

	if r.Total == nil || r.Total.String() != "800" || !r.Partial {
		t.Errorf("total: got %v partial=%v, want 800 partial", r.Total, r.Partial)
	}
	if got := r.Unrealized; got.Amount.String() != "-20" || got.Positions != 3 || got.Available != 2 || !got.Partial() {
		t.Errorf("unrealized: got %+v", got)
	}
	positions := r.Accounts[0].Positions
	if positions[0].Direction != 1 || positions[1].Direction != -1 || positions[2].Direction != 0 {
		t.Errorf("directions: %d %d %d", positions[0].Direction, positions[1].Direction, positions[2].Direction)
	}
	if positions[0].UnrealizedPLValue.Amount.String() != "20" || positions[2].UnrealizedPLValue != nil || positions[2].UnrealizedPL == nil {
		t.Errorf("position P/L conversion is wrong: %+v / %+v", positions[0], positions[2])
	}
	if positions[3].UnrealizedPL != nil || positions[3].Direction != 0 {
		t.Errorf("non-equity position got equity analytics: %+v", positions[3])
	}
	if r.Accounts[1].Value != nil || r.Accounts[1].Total == nil {
		t.Errorf("unconvertible account: %+v", r.Accounts[1])
	}
	if len(r.History) != 2 || r.History[0].Value.String() != "720" || r.History[1].Value != nil {
		t.Errorf("history: %+v", r.History)
	}

	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"total":"800"`, `"currency":"EUR"`, `"unrealized_pl":{"amount":"-20"`, `"direction":-1`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("JSON missing %s:\n%s", want, data)
		}
	}
}

func TestBuildWithoutRatesHasNoTotal(t *testing.T) {
	r := Build(Input{Snapshot: domain.Snapshot{Accounts: []domain.AccountPortfolio{{Portfolio: domain.Portfolio{Total: usd(5)}}}}}, "EUR")
	if r.Total != nil || r.Partial {
		t.Errorf("got total %v partial %v, want none", r.Total, r.Partial)
	}
}

func TestBuildMarksBrokerFailuresAsPartial(t *testing.T) {
	rates := fx.Rates{RublesPerUnit: map[string]decimal.Decimal{"USD": decimal.NewFromInt(80), "EUR": decimal.NewFromInt(100)}}
	r := Build(Input{Rates: rates, Snapshot: domain.Snapshot{
		Accounts: []domain.AccountPortfolio{{Portfolio: domain.Portfolio{Total: usd(5)}}},
		Failures: []domain.Failure{{Broker: "IBKR", Err: errors.New("Gateway connection closed")}},
	}}, "USD")
	if !r.Partial || len(r.Failures) != 1 || r.Failures[0].Broker != "IBKR" || r.Failures[0].Error != "Gateway connection closed" {
		t.Errorf("failure not reported: partial=%v %+v", r.Partial, r.Failures)
	}
}
