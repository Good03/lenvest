// Package app turns command-line configuration into a ready-to-use dashboard
// so that every front end (terminal UI, CLI, HTTP API) starts the same way.
package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"lenvest/internal/broker/demo"
	"lenvest/internal/broker/ibkr"
	"lenvest/internal/broker/tinvest"
	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
	"lenvest/internal/service"
)

// Sources lists the accepted values of Config.Source.
const Sources = "demo, tinvest, tinvest-sandbox, ibkr, or combined"

type Config struct {
	Source       string
	IBKRPort     int
	IBKRClientID int64
	// DataDir holds .env and the history files. Empty means the working directory.
	DataDir string
	// MinRecordInterval is passed to service.Dashboard. Zero saves history on every refresh.
	MinRecordInterval time.Duration
}

// RatesTTL is how long Bank of Russia rates are reused. The feed changes once a day.
const RatesTTL = time.Hour

// App is a configured portfolio source. Close it to release broker connections.
type App struct {
	Dashboard service.Dashboard
	// Label describes the source for display, such as "IBKR :4002 · read only".
	Label   string
	brokers []domain.Broker
	store   *history.Store
}

func Open(cfg Config) (*App, error) {
	a := &App{}
	dataDir := cfg.DataDir
	if dataDir == "" {
		dataDir = "."
	}
	rateSource := demo.Rates
	var historyStore service.HistoryStore = &demo.History{}
	switch cfg.Source {
	case "demo":
		a.brokers = demo.Brokers()
		a.Label = "Demo · fictional data"
	case "tinvest", "tinvest-sandbox", "ibkr", "combined":
		if err := os.MkdirAll(dataDir, 0700); err != nil {
			return nil, fmt.Errorf("create data directory: %w", err)
		}
		rateSource = (&fx.Cache{Fetch: fx.BankOfRussia, TTL: RatesTTL}).Rates
		historyPath := "lenvest-history.sqlite"
		if cfg.Source != "ibkr" {
			sandbox := cfg.Source == "tinvest-sandbox"
			token, err := loadTInvestToken(filepath.Join(dataDir, ".env"))
			if err != nil {
				return nil, err
			}
			broker, err := tinvest.New(token, sandbox)
			if err != nil {
				return nil, err
			}
			a.brokers = append(a.brokers, broker)
			a.Label = "T-Investments · read only"
			if sandbox {
				a.Label = "T-Investments sandbox · read only"
				historyPath = "lenvest-history-sandbox.sqlite"
			}
		}
		if cfg.Source == "ibkr" || cfg.Source == "combined" {
			broker, err := ibkr.New(cfg.IBKRPort, cfg.IBKRClientID)
			if err != nil {
				a.Close()
				return nil, err
			}
			a.brokers = append(a.brokers, broker)
			a.Label = fmt.Sprintf("IBKR :%d · read only", cfg.IBKRPort)
			if cfg.Source == "combined" {
				a.Label = "T-Investments + " + a.Label
			}
			historyPath = fmt.Sprintf("lenvest-history-%s-%d.sqlite", cfg.Source, cfg.IBKRPort)
		}
		a.store = history.NewStore(filepath.Join(dataDir, historyPath))
		historyStore = a.store
	default:
		return nil, fmt.Errorf("unknown source %q (use %s)", cfg.Source, Sources)
	}

	a.Dashboard = service.Dashboard{
		Portfolio:         service.Portfolio{Brokers: a.brokers},
		Rates:             rateSource,
		History:           historyStore,
		MinRecordInterval: cfg.MinRecordInterval,
	}
	return a, nil
}

func (a *App) Close() error {
	var errs []error
	if a.store != nil {
		errs = append(errs, a.store.Close())
	}
	for _, broker := range a.brokers {
		errs = append(errs, broker.Close())
	}
	return errors.Join(errs...)
}
