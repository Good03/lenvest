package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/shopspring/decimal"
	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
)

func TestOverviewAndPositionsReportGainsAndNativePriceChanges(t *testing.T) {
	m := New(context.Background(), nil, "Test")
	now := time.Now()
	account := domain.AccountPortfolio{Broker: "Test", Account: domain.Account{ID: "one"}}
	up := domain.Position{Equity: true, InstrumentID: "up", Symbol: "UP",
		Price:        &domain.Money{Currency: "USD", Amount: decimal.NewFromInt(90)},
		UnrealizedPL: &domain.Money{Currency: "USD", Amount: decimal.NewFromInt(25)},
	}
	down := domain.Position{Equity: true, InstrumentID: "down", Symbol: "DOWN",
		Price:        &domain.Money{Currency: "USD", Amount: decimal.NewFromInt(110)},
		UnrealizedPL: &domain.Money{Currency: "USD", Amount: decimal.NewFromInt(-50)},
	}
	account.Positions = []domain.Position{up, down}
	m.snapshot = domain.Snapshot{FetchedAt: now, Accounts: []domain.AccountPortfolio{account}}
	m.rates = fx.Rates{RublesPerUnit: map[string]decimal.Decimal{
		"USD": decimal.NewFromInt(80), "EUR": decimal.NewFromInt(100),
	}}
	m.history = []history.Sample{
		{At: now.Add(-2 * time.Hour)},
		{At: now.Add(-time.Hour), Quotes: []history.Quote{
			{Key: history.QuoteKey(account, up), Price: domain.Money{Currency: "USD", Amount: decimal.NewFromInt(100)}},
			{Key: history.QuoteKey(account, down), Price: domain.Money{Currency: "USD", Amount: decimal.NewFromInt(100)}},
		}},
		{At: now, Quotes: []history.Quote{{Key: history.QuoteKey(account, up), Price: *up.Price}}},
	}
	m.rebuild()
	overview := m.View().Content
	if !strings.Contains(overview, m.styles.falling.Render("-20.00 EUR")) {
		t.Errorf("overview did not highlight the loss:\n%s", overview)
	}
	m.selectTab(positions)
	raw := m.View().Content
	for _, want := range []string{
		m.styles.rising.Render("UP"), m.styles.rising.Render("+20.00 EUR"), m.styles.falling.Render("↓"),
		m.styles.falling.Render("DOWN"), m.styles.falling.Render("-40.00 EUR"), m.styles.rising.Render("↑"),
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("missing %q in positions:\n%s", want, raw)
		}
	}
	if text := ansi.Strip(raw); strings.Contains(text, "since ") || strings.Contains(text, "%") {
		t.Errorf("unexpected price-change text:\n%s", text)
	}
	m.currencyIndex = 1
	m.width = 44
	m.rebuild()
	raw = m.View().Content
	if !strings.Contains(raw, m.styles.rising.Render("+25.00 USD")) || !strings.Contains(raw, m.styles.falling.Render("↓")) {
		t.Errorf("currency switch or narrow layout lost position data:\n%s", raw)
	}
}
