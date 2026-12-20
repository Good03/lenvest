package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
)

type fakeBroker struct {
	name string
	err  error
}

func (b fakeBroker) Name() string { return b.name }
func (b fakeBroker) GetAccounts(context.Context) ([]domain.Account, error) {
	return []domain.Account{{ID: b.name}}, b.err
}
func (b fakeBroker) GetPortfolio(context.Context, domain.Account) (domain.Portfolio, error) {
	return domain.Portfolio{Total: &domain.Money{Amount: decimal.NewFromInt(10), Currency: "EUR"}}, nil
}
func (fakeBroker) Close() error { return nil }

type memoryStore struct{ samples []history.Sample }

func (s *memoryStore) Append(_ context.Context, sample history.Sample) error {
	s.samples = append(s.samples, sample)
	return nil
}
func (s *memoryStore) Recent(_ context.Context, limit int) ([]history.Sample, error) {
	return s.samples[max(0, len(s.samples)-limit):], nil
}

func rates(context.Context) (fx.Rates, error) { return fx.Rates{}, nil }

func TestRefreshKeepsWorkingBrokersWhenOneFails(t *testing.T) {
	offline := errors.New("gateway closed")
	store := &memoryStore{}
	dashboard := Dashboard{
		Portfolio: Portfolio{Brokers: []domain.Broker{fakeBroker{name: "A"}, fakeBroker{name: "B", err: offline}}},
		Rates:     rates, History: store,
	}
	data, err := dashboard.Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Snapshot.Accounts) != 1 || data.Snapshot.Accounts[0].Broker != "A" {
		t.Fatalf("unexpected accounts: %+v", data.Snapshot.Accounts)
	}
	if f := data.Snapshot.Failures; len(f) != 1 || f[0].Broker != "B" || !errors.Is(f[0].Err, offline) {
		t.Fatalf("unexpected failures: %+v", f)
	}
	if len(store.samples) != 0 {
		t.Errorf("saved a partial total to history: %+v", store.samples)
	}

	dashboard.Portfolio.Brokers[0] = fakeBroker{name: "A", err: offline}
	if _, err := dashboard.Refresh(context.Background()); !errors.Is(err, offline) {
		t.Errorf("expected an error when every broker fails, got %v", err)
	}
}

func TestRefreshRespectsMinRecordInterval(t *testing.T) {
	store := &memoryStore{}
	dashboard := Dashboard{
		Portfolio: Portfolio{Brokers: []domain.Broker{fakeBroker{name: "A"}}},
		Rates:     rates, History: store, MinRecordInterval: time.Hour,
	}
	for range 3 {
		data, err := dashboard.Refresh(context.Background())
		if err != nil || data.HistoryErr != nil {
			t.Fatal(err, data.HistoryErr)
		}
		if len(data.History) != 1 {
			t.Fatalf("got %d history samples, want 1", len(data.History))
		}
	}
	store.samples[0].At = store.samples[0].At.Add(-2 * time.Hour)
	if data, _ := dashboard.Refresh(context.Background()); len(data.History) != 2 {
		t.Fatalf("did not record after the interval: %d samples", len(data.History))
	}

	dashboard.MinRecordInterval = 0
	dashboard.Refresh(context.Background())
	if len(store.samples) != 3 {
		t.Errorf("zero interval should record every refresh, got %d samples", len(store.samples))
	}
}
