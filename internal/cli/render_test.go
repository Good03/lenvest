package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"lenvest/internal/report"
)

func TestSummaryTextMarksPartialAndFailures(t *testing.T) {
	total := decimal.NewFromInt(35)
	r := report.Report{
		Currency: "EUR", Total: &total, Partial: true, FetchedAt: time.Now(),
		RatesDate:  time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
		Failures:   []report.Failure{{Broker: "IBKR", Error: "Gateway connection closed"}},
		Unrealized: report.Unrealized{Amount: decimal.RequireFromString("-1.5"), Positions: 2, Available: 1},
		Accounts: []report.Account{{Broker: "T-Investments", ID: "1",
			Total: &report.Money{Amount: decimal.NewFromInt(35), Currency: "EUR"},
			Value: &report.Money{Amount: decimal.NewFromInt(35), Currency: "EUR"}}},
	}
	var out bytes.Buffer
	if err := Summary(&out, r, "text"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Partial portfolio value  35.00 EUR", "-1.50 EUR (partial, 1 of 2 positions)", "Bank of Russia, 2026-12-19",
		"T-Investments · 1", "Warning: IBKR unavailable: Gateway connection closed",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q:\n%s", want, out.String())
		}
	}
}

func TestMoneyTextFallsBackToNative(t *testing.T) {
	original := &report.Money{Amount: decimal.RequireFromString("0.0000012"), Currency: "XYZ"}
	if got := moneyText(original, nil); got != "0.0000012 XYZ (native)" {
		t.Errorf("got %q", got)
	}
	if got := signedMoneyText(&report.Money{Amount: decimal.NewFromInt(3), Currency: "USD"}, &report.Money{Amount: decimal.NewFromInt(2), Currency: "EUR"}); got != "+2.00 EUR" {
		t.Errorf("got %q", got)
	}
}
