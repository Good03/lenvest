// Package api serves portfolio reports as read-only JSON over HTTP.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"lenvest/internal/report"
	"lenvest/internal/service"
)

// Server answers API requests from a cached dashboard refresh.
type Server struct {
	Refresh func(context.Context) (service.DashboardData, error)
	History service.HistoryStore
	// Token is the bearer token every /v1 route except health requires. It must not be empty.
	Token string
	// CacheTTL is how long a refresh is reused for GET requests.
	CacheTTL time.Duration
	// Source describes the portfolio source in the health response.
	Source string
	// RefreshTimeout bounds one refresh. Zero means 30 seconds.
	RefreshTimeout time.Duration

	now func() time.Time

	mu        sync.Mutex
	data      service.DashboardData
	fetchedAt time.Time
}

// Handler returns the API routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	routes := []struct {
		method, path string
		handler      http.Handler
	}{
		{"GET", "/v1/health", http.HandlerFunc(s.health)},
		{"GET", "/v1/summary", s.auth(s.summary)},
		{"GET", "/v1/accounts", s.auth(s.accounts)},
		{"GET", "/v1/positions", s.auth(s.positions)},
		{"GET", "/v1/history", s.auth(s.history)},
		{"POST", "/v1/refresh", s.auth(s.refresh)},
	}
	for _, route := range routes {
		mux.Handle(route.method+" "+route.path, route.handler)
		// Answer other methods in JSON too, instead of the catch-all 404.
		mux.HandleFunc(route.path, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Allow", route.method)
			writeError(w, http.StatusMethodNotAllowed, "use "+route.method)
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	return mux
}

func (s *Server) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *Server) auth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if s.Token == "" || !ok || subtle.ConstantTimeCompare([]byte(token), []byte(s.Token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="lenvest"`)
			writeError(w, http.StatusUnauthorized, "missing or invalid bearer token")
			return
		}
		next(w, r)
	})
}

// Data returns the cached refresh, refreshing first when it is older than
// CacheTTL or force is set. Concurrent callers share one refresh.
func (s *Server) Data(ctx context.Context, force bool) (service.DashboardData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !force && !s.fetchedAt.IsZero() && s.clock().Sub(s.fetchedAt) < s.CacheTTL {
		return s.data, nil
	}
	timeout := s.RefreshTimeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	data, err := s.Refresh(ctx)
	if err != nil {
		return service.DashboardData{}, err
	}
	s.data, s.fetchedAt = data, s.clock()
	return data, nil
}

func (s *Server) report(w http.ResponseWriter, r *http.Request, force bool) (report.Report, bool) {
	currency, ok := currencyParam(w, r)
	if !ok {
		return report.Report{}, false
	}
	data, err := s.Data(r.Context(), force)
	if err != nil {
		writeError(w, http.StatusBadGateway, "portfolio refresh failed: "+err.Error())
		return report.Report{}, false
	}
	rep := report.Build(report.Input{Snapshot: data.Snapshot, Rates: data.Rates, History: data.History}, currency)
	return rep, true
}

type healthResponse struct {
	Status    string    `json:"status"`
	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetched_at,omitzero"`
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	fetchedAt := s.fetchedAt
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok", Source: s.Source, FetchedAt: fetchedAt})
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	if rep, ok := s.report(w, r, false); ok {
		writeJSON(w, http.StatusOK, summaryOf(rep))
	}
}

func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	if rep, ok := s.report(w, r, true); ok {
		writeJSON(w, http.StatusOK, summaryOf(rep))
	}
}

func summaryOf(rep report.Report) report.Report {
	rep.History = nil
	accounts := make([]report.Account, len(rep.Accounts))
	for i, account := range rep.Accounts {
		account.Positions = nil
		accounts[i] = account
	}
	rep.Accounts = accounts
	return rep
}

func (s *Server) accounts(w http.ResponseWriter, r *http.Request) {
	rep, ok := s.report(w, r, false)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Accounts []report.Account `json:"accounts"`
		Failures []report.Failure `json:"failures"`
	}{summaryOf(rep).Accounts, rep.Failures})
}

// Position is a holding together with the account it belongs to.
type Position struct {
	Broker    string `json:"broker"`
	AccountID string `json:"account_id"`
	Account   string `json:"account"`
	report.Position
}

func (s *Server) positions(w http.ResponseWriter, r *http.Request) {
	rep, ok := s.report(w, r, false)
	if !ok {
		return
	}
	filter := r.URL.Query().Get("account")
	positions := []Position{}
	for _, account := range rep.Accounts {
		if filter != "" && !strings.EqualFold(filter, account.ID) && !strings.EqualFold(filter, account.Name) {
			continue
		}
		for _, position := range account.Positions {
			positions = append(positions, Position{Broker: account.Broker, AccountID: account.ID, Account: account.Name, Position: position})
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Currency  string           `json:"currency"`
		FetchedAt time.Time        `json:"fetched_at"`
		Positions []Position       `json:"positions"`
		Failures  []report.Failure `json:"failures"`
	}{rep.Currency, rep.FetchedAt, positions, rep.Failures})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	currency, ok := currencyParam(w, r)
	if !ok {
		return
	}
	limit := service.HistoryLimit
	if value := r.URL.Query().Get("limit"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 10000 {
			writeError(w, http.StatusBadRequest, "limit must be a whole number from 1 to 10000")
			return
		}
		limit = n
	}
	samples, err := s.History.Recent(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "history unavailable")
		return
	}
	points := report.Build(report.Input{History: samples}, currency).History
	if points == nil {
		points = []report.HistoryPoint{}
	}
	writeJSON(w, http.StatusOK, struct {
		Currency string                `json:"currency"`
		Points   []report.HistoryPoint `json:"points"`
	}{currency, points})
}

func currencyParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	currency := strings.ToUpper(r.URL.Query().Get("currency"))
	if currency == "" {
		return "EUR", true
	}
	if len(currency) != 3 || strings.ContainsFunc(currency, func(c rune) bool { return c < 'A' || c > 'Z' }) {
		writeError(w, http.StatusBadRequest, "currency must be a three-letter code such as EUR")
		return "", false
	}
	return currency, true
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{message})
}
