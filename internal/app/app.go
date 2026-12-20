// Package app turns command-line configuration into a ready-to-use dashboard
// so that every front end (terminal UI, CLI, HTTP API) starts the same way.
package app

import (
	"context"
	"errors"
	"fmt"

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
	// EnvPath is the .env file read for TINVEST_TOKEN when the environment does not set it.
	EnvPath string
}

// App is a configured portfolio source. Close it to release broker connections.
type App struct {
	Dashboard service.Dashboard
	// Label describes the source for display, such as "IBKR :4002 · read only".
	Label   string
	brokers []domain.Broker
}

func Open(cfg Config) (*App, error) {
	a := &App{}
	rateSource := demo.Rates
	recordHistory := demo.History
	switch cfg.Source {
	case "demo":
		a.brokers = demo.Brokers()
		a.Label = "Demo · fictional data"
	case "tinvest", "tinvest-sandbox", "ibkr", "combined":
		rateSource = fx.BankOfRussia
		historyPath := "lenvest-history.sqlite"
		if cfg.Source != "ibkr" {
			sandbox := cfg.Source == "tinvest-sandbox"
			token, err := loadTInvestToken(cfg.EnvPath)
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
		recordHistory = func(ctx context.Context, sample *history.Sample) ([]history.Sample, error) {
			return history.Record(ctx, historyPath, sample)
		}
	default:
		return nil, fmt.Errorf("unknown source %q (use %s)", cfg.Source, Sources)
	}

	a.Dashboard = service.Dashboard{
		Portfolio:     service.Portfolio{Brokers: a.brokers},
		Rates:         rateSource,
		RecordHistory: recordHistory,
	}
	return a, nil
}

func (a *App) Close() error {
	var errs []error
	for _, broker := range a.brokers {
		errs = append(errs, broker.Close())
	}
	return errors.Join(errs...)
}
