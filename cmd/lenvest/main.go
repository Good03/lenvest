package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"lenvest/internal/app"
	"lenvest/internal/tui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	source := flag.String("source", "demo", "portfolio source: "+app.Sources)
	ibkrPort := flag.Int("ibkr-port", 4002, "local IBKR socket port")
	ibkrClientID := flag.Int64("ibkr-client-id", 1, "IBKR API client ID")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected positional arguments (see -help)")
	}

	a, err := app.Open(app.Config{
		Source: *source, IBKRPort: *ibkrPort, IBKRClientID: *ibkrClientID, EnvPath: ".env",
	})
	if err != nil {
		return err
	}
	defer a.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err = tea.NewProgram(tui.New(ctx, a.Dashboard.Refresh, a.Label)).Run()
	return err
}
