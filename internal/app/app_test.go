package app

import (
	"context"
	"testing"

	"lenvest/internal/report"
)

func TestDemoSourceProducesAReport(t *testing.T) {
	a, err := Open(Config{Source: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	data, err := a.Dashboard.Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r := report.Build(report.Input{Snapshot: data.Snapshot, Rates: data.Rates, History: data.History}, "EUR")
	if r.Total == nil || r.Total.StringFixed(2) != "14450.00" || r.Partial {
		t.Errorf("demo total: got %v partial=%v", r.Total, r.Partial)
	}
	if len(r.Accounts) != 2 || r.Unrealized.Positions != 5 || r.Unrealized.Partial() {
		t.Errorf("demo report: %d accounts, %+v", len(r.Accounts), r.Unrealized)
	}
	if len(r.History) == 0 {
		t.Error("demo history is empty")
	}
}

func TestUnknownSource(t *testing.T) {
	if _, err := Open(Config{Source: "nope"}); err == nil {
		t.Fatal("expected an error")
	}
}
