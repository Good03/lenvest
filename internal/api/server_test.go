package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
	"lenvest/internal/service"
)

const token = "test-token-0123456789"

type memoryStore struct{ samples []history.Sample }

func (s *memoryStore) Append(_ context.Context, sample history.Sample) error {
	s.samples = append(s.samples, sample)
	return nil
}
func (s *memoryStore) Recent(_ context.Context, limit int) ([]history.Sample, error) {
	return s.samples[max(0, len(s.samples)-limit):], nil
}

func money(amount int64, currency string) *domain.Money {
	return &domain.Money{Amount: decimal.NewFromInt(amount), Currency: currency}
}

func newServer(t *testing.T) (*Server, *atomic.Int32, *error) {
	t.Helper()
	rates := fx.Rates{Date: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC), RublesPerUnit: map[string]decimal.Decimal{
		"RUB": decimal.NewFromInt(1), "EUR": decimal.NewFromInt(100), "USD": decimal.NewFromInt(80),
	}}
	calls := &atomic.Int32{}
	var fail error
	store := &memoryStore{samples: []history.Sample{
		{At: time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC), Rates: rates, Totals: []domain.Money{*money(100000, "RUB")}},
		{At: time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC), Rates: rates, Totals: []domain.Money{*money(120000, "RUB")}},
	}}
	server := &Server{
		Token: token, CacheTTL: time.Minute, Source: "Test", History: store,
		Refresh: func(context.Context) (service.DashboardData, error) {
			calls.Add(1)
			if fail != nil {
				return service.DashboardData{}, fail
			}
			return service.DashboardData{Rates: rates, Snapshot: domain.Snapshot{
				FetchedAt: time.Now(),
				Accounts: []domain.AccountPortfolio{
					{Broker: "T-Investments", Account: domain.Account{ID: "t1", Name: "Main"}, Portfolio: domain.Portfolio{
						Total:     money(80000, "RUB"),
						Positions: []domain.Position{{InstrumentID: "sber", Symbol: "SBER", Equity: true, Quantity: decimal.NewFromInt(10), Price: money(300, "RUB"), UnrealizedPL: money(500, "RUB")}},
					}},
					{Broker: "IBKR", Account: domain.Account{ID: "U1"}, Portfolio: domain.Portfolio{
						Total:     money(1000, "USD"),
						Positions: []domain.Position{{InstrumentID: "1", Symbol: "AAPL", Equity: true, Quantity: decimal.NewFromInt(2), Price: money(250, "USD")}},
					}},
				},
				Failures: []domain.Failure{{Broker: "Other", Err: errors.New("offline")}},
			}}, nil
		},
	}
	return server, calls, &fail
}

func get(t *testing.T, h http.Handler, method, path, auth string, into any) int {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if into != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatalf("%s %s: invalid JSON %q: %v", method, path, rec.Body.String(), err)
		}
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("%s %s: content type %q", method, path, ct)
	}
	return rec.Code
}

func TestAuthIsRequiredExceptForHealth(t *testing.T) {
	server, calls, _ := newServer(t)
	h := server.Handler()
	for _, auth := range []string{"", "wrong"} {
		var body struct{ Error string }
		if code := get(t, h, "GET", "/v1/summary", auth, &body); code != http.StatusUnauthorized || body.Error == "" {
			t.Errorf("auth %q: got %d %+v", auth, code, body)
		}
	}
	if code := get(t, h, "GET", "/v1/health", "", nil); code != http.StatusOK {
		t.Errorf("health: %d", code)
	}
	if calls.Load() != 0 {
		t.Error("an unauthenticated request reached the brokers")
	}
	server.Token = ""
	if code := get(t, h, "GET", "/v1/summary", "", nil); code != http.StatusUnauthorized {
		t.Errorf("empty server token allowed access: %d", code)
	}
}

func TestSummaryPositionsAndAccounts(t *testing.T) {
	server, calls, _ := newServer(t)
	h := server.Handler()

	var summary struct {
		Currency  string
		Total     string
		Partial   bool
		RatesDate string `json:"rates_date"`
		Failures  []struct{ Broker string }
		Accounts  []struct {
			Name      string
			Positions []any
		}
	}
	if code := get(t, h, "GET", "/v1/summary?currency=usd", token, &summary); code != http.StatusOK {
		t.Fatalf("summary: %d", code)
	}
	if summary.Currency != "USD" || summary.Total != "2000" || !summary.Partial || len(summary.Failures) != 1 ||
		len(summary.Accounts) != 2 || summary.Accounts[0].Positions != nil || !strings.HasPrefix(summary.RatesDate, "2026-12-19") {
		t.Errorf("unexpected summary: %+v", summary)
	}

	var positions struct {
		Positions []struct {
			Broker, AccountID, Symbol string
			AccountIDJSON             string                  `json:"account_id"`
			PriceValue                struct{ Amount string } `json:"price_value"`
		}
	}
	if code := get(t, h, "GET", "/v1/positions?account=u1&currency=EUR", token, &positions); code != http.StatusOK {
		t.Fatalf("positions: %d", code)
	}
	if len(positions.Positions) != 1 || positions.Positions[0].Symbol != "AAPL" || positions.Positions[0].AccountIDJSON != "U1" || positions.Positions[0].PriceValue.Amount != "200" {
		t.Errorf("unexpected positions: %+v", positions)
	}

	var accounts struct{ Accounts []struct{ ID string } }
	if code := get(t, h, "GET", "/v1/accounts", token, &accounts); code != http.StatusOK || len(accounts.Accounts) != 2 {
		t.Errorf("accounts: %d %+v", code, accounts)
	}
	if calls.Load() != 1 {
		t.Errorf("cache not used: %d refreshes", calls.Load())
	}
	if code := get(t, h, "POST", "/v1/refresh", token, nil); code != http.StatusOK || calls.Load() != 2 {
		t.Errorf("forced refresh: %d, %d refreshes", code, calls.Load())
	}
}

func TestHistoryAndValidation(t *testing.T) {
	server, calls, _ := newServer(t)
	h := server.Handler()
	var result struct {
		Currency string
		Points   []struct{ Value string }
	}
	if code := get(t, h, "GET", "/v1/history?limit=1", token, &result); code != http.StatusOK {
		t.Fatalf("history: %d", code)
	}
	if result.Currency != "EUR" || len(result.Points) != 1 || result.Points[0].Value != "1200" {
		t.Errorf("unexpected history: %+v", result)
	}
	if calls.Load() != 0 {
		t.Error("history contacted the brokers")
	}
	for _, path := range []string{"/v1/history?limit=0", "/v1/history?limit=x", "/v1/summary?currency=euro", "/v1/summary?currency=E1R"} {
		if code := get(t, h, "GET", path, token, nil); code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", path, code)
		}
	}
	if code := get(t, h, "GET", "/v1/nope", token, nil); code != http.StatusNotFound {
		t.Errorf("unknown route: %d", code)
	}
	if code := get(t, h, "DELETE", "/v1/summary", token, nil); code != http.StatusMethodNotAllowed {
		t.Errorf("wrong method: %d", code)
	}
}

func TestRefreshFailureAndSharedRefresh(t *testing.T) {
	server, calls, fail := newServer(t)
	h := server.Handler()
	*fail = errors.New("all brokers offline")
	var body struct{ Error string }
	if code := get(t, h, "GET", "/v1/summary", token, &body); code != http.StatusBadGateway || !strings.Contains(body.Error, "all brokers offline") {
		t.Errorf("failure: %d %+v", code, body)
	}
	*fail = nil

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { server.Data(context.Background(), false) })
	}
	wg.Wait()
	if calls.Load() != 2 {
		t.Errorf("concurrent requests made %d refreshes, want 1 after the failure", calls.Load()-1)
	}
}
