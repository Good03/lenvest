package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/shopspring/decimal"
	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
	"lenvest/internal/service"
)

func TestCurrencySwitchUpdatesOverviewPositionsAndHistory(t *testing.T) {
	model := New(context.Background(), nil, "Test")
	now := time.Now()
	rates := fx.Rates{Date: now, RublesPerUnit: map[string]decimal.Decimal{
		"EUR": decimal.NewFromInt(100), "USD": decimal.NewFromInt(80), "RUB": decimal.NewFromInt(1),
	}}
	price := domain.Money{Amount: decimal.NewFromInt(8), Currency: "USD"}
	total := domain.Money{Amount: decimal.NewFromInt(8000), Currency: "RUB"}
	snapshot := domain.Snapshot{FetchedAt: now, Accounts: []domain.AccountPortfolio{{
		Broker: "Test", Portfolio: domain.Portfolio{Total: &total, Positions: []domain.Position{{Symbol: "ABC", Price: &price}}},
	}}}
	samples := []history.Sample{
		{At: now.Add(-time.Hour), Rates: rates, Totals: []domain.Money{{Amount: decimal.NewFromInt(7600), Currency: "RUB"}}},
		{At: now, Rates: rates, Totals: []domain.Money{total}},
	}
	var view tea.Model = model
	view, _ = view.Update(refreshResult{data: service.DashboardData{Snapshot: snapshot, Rates: rates, History: samples}})
	assertText := func(want string) {
		t.Helper()
		if content := ansi.Strip(view.View().Content); !strings.Contains(content, want) {
			t.Errorf("missing %q in view:\n%s", want, content)
		}
	}
	key := func(r rune) { view, _ = view.Update(tea.KeyPressMsg{Code: r, Text: string(r)}) }

	assertText("80.00 EUR")
	key('c')
	assertText("100.00 USD")
	key('2')
	assertText("8.00 USD")
	key('3')
	assertText("Latest  100.00 USD")
	assertText("●")
	key('c')
	assertText("Latest  8000.00 RUB")
	key('2')
	assertText("640.00 RUB")
	key('c')
	assertText("6.40 EUR")
}

func TestRefreshFailurePreservesPortfolioAndLabelsMissingRates(t *testing.T) {
	model := New(context.Background(), nil, "Test")
	accounts := []domain.AccountPortfolio{
		{Broker: "Test", Portfolio: domain.Portfolio{Total: &domain.Money{Amount: decimal.NewFromInt(35), Currency: "EUR"}}},
		{Broker: "Test", Portfolio: domain.Portfolio{Total: &domain.Money{Amount: decimal.NewFromInt(15), Currency: "USD"}}},
	}
	data := service.DashboardData{Snapshot: domain.Snapshot{Accounts: accounts, FetchedAt: time.Now()}, RatesErr: errors.New("FX offline")}
	loaded, _ := model.Update(refreshResult{data: data})
	failed, _ := loaded.Update(refreshResult{data: service.DashboardData{RatesErr: data.RatesErr}, err: errors.New("broker offline")})
	view := ansi.Strip(failed.View().Content)
	for _, want := range []string{"Partial portfolio value in EUR", "35.00 EUR", "15.00 USD (native)", "Refresh failed", "broker offline"} {
		if !strings.Contains(view, want) {
			t.Errorf("missing %q in view:\n%s", want, view)
		}
	}
}

func TestBrokerFailureShowsPartialWarning(t *testing.T) {
	model := New(context.Background(), nil, "Test")
	snapshot := domain.Snapshot{FetchedAt: time.Now(),
		Accounts: []domain.AccountPortfolio{{Broker: "T-Investments", Portfolio: domain.Portfolio{Total: &domain.Money{Amount: decimal.NewFromInt(35), Currency: "EUR"}}}},
		Failures: []domain.Failure{{Broker: "IBKR", Err: errors.New("Gateway connection closed")}},
	}
	loaded, _ := model.Update(refreshResult{data: service.DashboardData{Snapshot: snapshot}})
	view := ansi.Strip(loaded.View().Content)
	for _, want := range []string{"Partial portfolio value in EUR", "35.00 EUR", "IBKR unavailable: Gateway connection closed"} {
		if !strings.Contains(view, want) {
			t.Errorf("missing %q in view:\n%s", want, view)
		}
	}
}
