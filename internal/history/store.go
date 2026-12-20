package history

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
	_ "modernc.org/sqlite"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
)

type Sample struct {
	At     time.Time
	Totals []domain.Money
	Rates  fx.Rates
	Quotes []Quote `json:",omitempty"`
}

func (s Sample) Value(currency string) (decimal.Decimal, bool) {
	var total decimal.Decimal
	for _, money := range s.Totals {
		value := s.Rates.Convert(&money, currency)
		if value == nil {
			return decimal.Zero, false
		}
		total = total.Add(value.Amount)
	}
	return total, len(s.Totals) > 0
}

// Store keeps portfolio samples in a SQLite file. The file is created and
// opened on first use, so a missing or locked file only fails history calls.
type Store struct {
	path string
	mu   sync.Mutex
	db   *sql.DB
}

func NewStore(path string) *Store { return &Store{path: path} }

func (s *Store) open(ctx context.Context) (*sql.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		return s.db, nil
	}
	// Create private files on platforms that support POSIX file permissions.
	file, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(s.path)
	if err != nil {
		return nil, err
	}
	uriPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	dsn := url.URL{Scheme: "file", Path: uriPath, RawQuery: "_pragma=busy_timeout%285000%29"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS portfolio_history (
		sampled_at INTEGER PRIMARY KEY,
		valuation TEXT NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}
	s.db = db
	return db, nil
}

// Append saves a sample. A sample with the same timestamp as a saved one is ignored.
func (s *Store) Append(ctx context.Context, sample Sample) error {
	db, err := s.open(ctx)
	if err != nil {
		return err
	}
	data, err := json.Marshal(sample)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO portfolio_history (sampled_at, valuation)
		VALUES (?, ?) ON CONFLICT(sampled_at) DO NOTHING`, sample.At.UnixMilli(), string(data))
	return err
}

// Recent returns up to limit of the latest samples, oldest first.
func (s *Store) Recent(ctx context.Context, limit int) ([]Sample, error) {
	db, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT valuation FROM portfolio_history
		ORDER BY sampled_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var samples []Sample
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var stored Sample
		if err := json.Unmarshal(data, &stored); err != nil {
			return nil, err
		}
		samples = append(samples, stored)
	}
	slices.Reverse(samples)
	return samples, rows.Err()
}

func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}
