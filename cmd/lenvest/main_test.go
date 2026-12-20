package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
)

func TestSummaryJSON(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"summary", "-format", "json", "-currency", "eur"}, &out); err != nil {
		t.Fatal(err)
	}
	var summary struct {
		Currency string
		Total    string
		Partial  bool
		Accounts []struct {
			Broker    string
			Positions []any
		}
	}
	if err := json.Unmarshal(out.Bytes(), &summary); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if summary.Currency != "EUR" || summary.Total != "14450" || summary.Partial || len(summary.Accounts) != 2 || summary.Accounts[0].Positions != nil {
		t.Errorf("unexpected summary: %+v", summary)
	}
}

func TestPositionsTextFiltersByAccount(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"positions", "-account", "Local brokerage", "-currency", "RUB"}, &out); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"SBER", "301.70 RUB", "-5400.00 RUB", "LKOH"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "AAPL") {
		t.Errorf("account filter ignored:\n%s", text)
	}
}

func TestHistoryReadsSavedSnapshotsWithoutBrokers(t *testing.T) {
	dir := t.TempDir()
	store := history.NewStore(filepath.Join(dir, "lenvest-history-ibkr-4002.sqlite"))
	rates := fx.Rates{RublesPerUnit: map[string]decimal.Decimal{"RUB": decimal.NewFromInt(1), "EUR": decimal.NewFromInt(100)}}
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for i, total := range []int64{100000, 120000} {
		sample := history.Sample{At: at.AddDate(0, 0, i), Rates: rates, Totals: []domain.Money{{Amount: decimal.NewFromInt(total), Currency: "RUB"}}}
		if err := store.Append(context.Background(), sample); err != nil {
			t.Fatal(err)
		}
	}
	store.Close()

	var out bytes.Buffer
	if err := run([]string{"history", "-source", "ibkr", "-data-dir", dir, "-format", "json", "-limit", "1"}, &out); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Currency string
		Points   []struct{ Value string }
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out.String())
	}
	if result.Currency != "EUR" || len(result.Points) != 1 || result.Points[0].Value != "1200" {
		t.Errorf("unexpected history: %+v", result)
	}
}

func TestBadArguments(t *testing.T) {
	for _, args := range [][]string{{"nope"}, {"summary", "-format", "xml"}, {"summary", "extra"}, {"history", "-limit", "0"}} {
		if err := run(args, &bytes.Buffer{}); err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
}
