package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"lenvest/internal/app"
	"lenvest/internal/cli"
	"lenvest/internal/report"
	"lenvest/internal/service"
	"lenvest/internal/tui"
)

// Exit codes: 0 success, 1 failure, 2 printed but incomplete (a broker,
// exchange rate or history file was unavailable).
const exitPartial = 2

var errPartial = errors.New("partial result")

const usage = `Usage: lenvest [command] [flags]

Commands:
  tui        Interactive dashboard (default)
  summary    Portfolio value, unrealized P/L and account totals
  positions  Holdings with quantity, price, average price and P/L
  history    Saved portfolio values, without contacting brokers
  record     Fetch the portfolio once and save it to history
  serve      Read-only JSON API for scripts and bots (needs LENVEST_API_TOKEN)

Run "lenvest <command> -help" for the flags of a command.
Exit codes: 0 success, 1 error, 2 partial result.
`

func main() {
	err := run(os.Args[1:], os.Stdout)
	switch {
	case errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errPartial):
		os.Exit(exitPartial)
	case err != nil:
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type commonFlags struct {
	set                       *flag.FlagSet
	source, dataDir           string
	ibkrPort                  int
	ibkrClientID              int64
	currency, format, account string
	limit                     int
}

func newFlags(name string, output bool) *commonFlags {
	return newFlagsWithClientID(name, output, 1)
}

func newFlagsWithClientID(name string, output bool, ibkrClientID int64) *commonFlags {
	f := &commonFlags{set: flag.NewFlagSet("lenvest "+name, flag.ContinueOnError)}
	f.set.StringVar(&f.source, "source", "demo", "portfolio source: "+app.Sources)
	f.set.IntVar(&f.ibkrPort, "ibkr-port", 4002, "local IBKR socket port")
	f.set.Int64Var(&f.ibkrClientID, "ibkr-client-id", ibkrClientID, "IBKR API client ID")
	f.set.StringVar(&f.dataDir, "data-dir", envOr("LENVEST_DATA_DIR", "."), "directory for .env and history files (env LENVEST_DATA_DIR)")
	if output {
		f.set.StringVar(&f.currency, "currency", "EUR", "reporting currency: EUR, USD or RUB")
		f.set.StringVar(&f.format, "format", "text", "output format: "+cli.Formats)
	}
	return f
}

func (f *commonFlags) parse(args []string) error {
	if err := f.set.Parse(args); err != nil {
		return err
	}
	if f.set.NArg() != 0 {
		return fmt.Errorf("unexpected arguments %q (see -help)", f.set.Args())
	}
	f.currency = strings.ToUpper(f.currency)
	if f.format != "" {
		return cli.CheckFormat(f.format)
	}
	return nil
}

func (f *commonFlags) open() (*app.App, error) {
	return f.openWith(0)
}

func (f *commonFlags) openWith(minRecordInterval time.Duration) (*app.App, error) {
	return app.Open(app.Config{
		Source: f.source, IBKRPort: f.ibkrPort, IBKRClientID: f.ibkrClientID, DataDir: f.dataDir,
		MinRecordInterval: minRecordInterval,
	})
}

func run(args []string, stdout io.Writer) error {
	command := "tui"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	switch command {
	case "tui":
		return runTUI(args)
	case "summary", "positions", "record":
		return runReport(command, args, stdout)
	case "history":
		return runHistory(args, stdout)
	case "serve":
		return runServe(args, stdout)
	case "help":
		fmt.Fprint(stdout, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q\n\n%s", command, usage)
	}
}

func runTUI(args []string) error {
	f := newFlags("tui", false)
	f.set.Usage = func() { fmt.Fprint(f.set.Output(), usage+"\nFlags:\n"); f.set.PrintDefaults() }
	if err := f.parse(args); err != nil {
		return err
	}
	a, err := f.open()
	if err != nil {
		return err
	}
	defer a.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err = tea.NewProgram(tui.New(ctx, a.Dashboard.Refresh, a.Label)).Run()
	return err
}

// runReport fetches the portfolio once. summary and positions print it; record only saves it.
func runReport(command string, args []string, stdout io.Writer) error {
	f := newFlags(command, command != "record")
	if command == "positions" {
		f.set.StringVar(&f.account, "account", "", "only show the account with this ID or name")
	}
	if err := f.parse(args); err != nil {
		return err
	}
	a, err := f.open()
	if err != nil {
		return err
	}
	defer a.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	data, err := a.Dashboard.Refresh(ctx)
	if err != nil {
		return err
	}
	r := report.Build(report.Input{Snapshot: data.Snapshot, Rates: data.Rates, History: data.History}, f.currency)
	partial := warn(data) || r.Partial || (r.Total == nil && len(r.Accounts) > 0)

	switch command {
	case "summary":
		err = cli.Summary(stdout, r, f.format)
	case "positions":
		err = cli.Positions(stdout, r, f.account, f.format)
	case "record":
		if data.HistoryErr == nil {
			fmt.Fprintf(stdout, "Recorded %d accounts at %s\n", len(r.Accounts), r.FetchedAt.Local().Format("2006-01-02 15:04:05"))
		}
		partial = data.HistoryErr != nil || len(r.Failures) > 0
	}
	if err != nil {
		return err
	}
	if partial {
		return errPartial
	}
	return nil
}

func runHistory(args []string, stdout io.Writer) error {
	f := newFlags("history", true)
	f.set.IntVar(&f.limit, "limit", service.HistoryLimit, "number of latest snapshots to show")
	if err := f.parse(args); err != nil {
		return err
	}
	if f.limit < 1 {
		return fmt.Errorf("-limit must be at least 1")
	}
	a, err := f.open()
	if err != nil {
		return err
	}
	defer a.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	samples, err := a.Dashboard.History.Recent(ctx, f.limit)
	if err != nil {
		return fmt.Errorf("read history: %w", err)
	}
	r := report.Build(report.Input{History: samples}, f.currency)
	return cli.History(stdout, r.History, f.currency, f.format)
}

// warn prints non-fatal refresh problems to stderr and reports whether there were any.
func warn(data service.DashboardData) bool {
	if data.RatesErr != nil {
		fmt.Fprintln(os.Stderr, "Warning: exchange rates unavailable:", data.RatesErr)
	}
	if data.HistoryErr != nil {
		fmt.Fprintln(os.Stderr, "Warning: history unavailable:", data.HistoryErr)
	}
	return data.RatesErr != nil || data.HistoryErr != nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
