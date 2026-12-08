package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"lenvest/internal/broker/demo"
	"lenvest/internal/broker/ibkr"
	"lenvest/internal/broker/tinvest"
	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
	"lenvest/internal/service"
	"lenvest/internal/tui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	source := flag.String("source", "demo", "portfolio source: demo, tinvest, tinvest-sandbox, ibkr, or combined")
	ibkrPort := flag.Int("ibkr-port", 4002, "local IBKR socket port")
	ibkrClientID := flag.Int64("ibkr-client-id", 1, "IBKR API client ID")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments (see -help)")
	}

	var brokers []domain.Broker
	var label string
	rateSource := demo.Rates
	recordHistory := demo.History
	switch *source {
	case "demo":
		brokers = demo.Brokers()
		label = "Demo · fictional data"
	case "tinvest", "tinvest-sandbox", "ibkr", "combined":
		rateSource = fx.BankOfRussia
		historyPath := "lenvest-history.sqlite"
		if *source != "ibkr" {
			sandbox := *source == "tinvest-sandbox"
			token, err := loadTInvestToken(".env")
			if err != nil {
				return err
			}
			broker, err := tinvest.New(token, sandbox)
			if err != nil {
				return err
			}
			defer broker.Close()
			brokers = append(brokers, broker)
			label = "T-Investments · read only"
			if sandbox {
				label = "T-Investments sandbox · read only"
				historyPath = "lenvest-history-sandbox.sqlite"
			}
		}
		if *source == "ibkr" || *source == "combined" {
			broker, err := ibkr.New(*ibkrPort, *ibkrClientID)
			if err != nil {
				return err
			}
			defer broker.Close()
			brokers = append(brokers, broker)
			label = fmt.Sprintf("IBKR :%d · read only", *ibkrPort)
			if *source == "combined" {
				label = "T-Investments + " + label
			}
			historyPath = fmt.Sprintf("lenvest-history-%s-%d.sqlite", *source, *ibkrPort)
		}
		recordHistory = func(ctx context.Context, sample *history.Sample) ([]history.Sample, error) {
			return history.Record(ctx, historyPath, sample)
		}
	default:
		return fmt.Errorf("unknown source %q (see -help)", *source)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	dashboard := service.Dashboard{
		Portfolio:     service.Portfolio{Brokers: brokers},
		Rates:         rateSource,
		RecordHistory: recordHistory,
	}
	_, err := tea.NewProgram(tui.New(ctx, dashboard.Refresh, label)).Run()
	return err
}
