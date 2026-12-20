package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lenvest/internal/api"
	"lenvest/internal/app"
)

func runServe(args []string, stdout io.Writer) error {
	// A different IBKR client ID lets the dashboard and the API run side by side.
	f := newFlagsWithClientID("serve", false, 2)
	addr := f.set.String("addr", "127.0.0.1:8080", "listen address; keep it on localhost unless a private network protects it")
	cacheTTL := f.set.Duration("cache-ttl", time.Minute, "how long a portfolio refresh is reused for GET requests")
	recordEvery := f.set.Duration("record-every", time.Hour, "how often to refresh and save a history snapshot")
	if err := f.parse(args); err != nil {
		return err
	}
	if *recordEvery < time.Minute {
		return fmt.Errorf("-record-every must be at least 1m")
	}
	token, err := app.LoadSecret(app.APITokenKey, f.dataDir)
	if err != nil {
		return fmt.Errorf("API token: %w", err)
	}
	if len(token) < 16 {
		return fmt.Errorf("%s must be at least 16 characters", app.APITokenKey)
	}

	// Allow some timer drift so a scheduled refresh is not skipped for being a moment early.
	a, err := f.openWith(*recordEvery * 9 / 10)
	if err != nil {
		return err
	}
	defer a.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	server := &api.Server{
		Refresh: a.Dashboard.Refresh, History: a.Dashboard.History,
		Token: token, CacheTTL: *cacheTTL, Source: a.Label,
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	httpServer := &http.Server{
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go record(ctx, server, *recordEvery)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		httpServer.Shutdown(shutdown)
	}()

	fmt.Fprintf(stdout, "Serving %s on http://%s (Ctrl+C to stop)\n", a.Label, listener.Addr())
	if err := httpServer.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// record refreshes the portfolio at start-up and then every interval, so
// history is saved even when no client asks for data.
func record(ctx context.Context, server *api.Server, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if _, err := server.Data(ctx, true); err != nil && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "Warning: scheduled refresh failed:", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
