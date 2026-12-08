package ibkr

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/scmhub/ibapi"

	"lenvest/internal/domain"
)

const host = "127.0.0.1"

var disableSDKLogging sync.Once

type Broker struct {
	port     int
	clientID int64
	mu       sync.Mutex
	client   *ibapi.EClient
	events   *callbacks
}

var _ domain.Broker = (*Broker)(nil)

func New(port int, clientID int64) (*Broker, error) {
	if port < 1 || port > 65535 {
		return nil, fmt.Errorf("IBKR port must be between 1 and 65535")
	}
	if clientID < 1 || clientID > 2147483647 {
		return nil, fmt.Errorf("IBKR client ID must be between 1 and 2147483647")
	}
	disableSDKLogging.Do(func() {
		ibapi.SetLogger(ibapi.Logger().Output(io.Discard))
	})
	return &Broker{port: port, clientID: clientID}, nil
}

func (*Broker) Name() string { return "IBKR" }

func (b *Broker) GetAccounts(ctx context.Context) ([]domain.Account, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.disconnect(); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	events := newCallbacks()
	client := ibapi.NewEClient(events)
	if err := client.ConnectContext(ctx, host, b.port, b.clientID); err != nil {
		return nil, fmt.Errorf("connect to Gateway at %s:%d: %w", host, b.port, err)
	}
	if _, err := wait(ctx, client.Ctx(), events.errors, events.ready); err != nil {
		client.Disconnect()
		return nil, fmt.Errorf("initialize Gateway session: %w", err)
	}
	ids, err := wait(ctx, client.Ctx(), events.errors, events.accounts)
	if err != nil {
		client.Disconnect()
		return nil, fmt.Errorf("read managed accounts: %w", err)
	}
	b.client, b.events = client, events

	var accounts []domain.Account
	slices.Sort(ids)
	for _, id := range slices.Compact(ids) {
		if id = strings.TrimSpace(id); id != "" {
			accounts = append(accounts, domain.Account{ID: id})
		}
	}
	return accounts, nil
}

func (b *Broker) GetPortfolio(ctx context.Context, account domain.Account) (domain.Portfolio, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.client == nil || !b.client.IsConnected() {
		return domain.Portfolio{}, fmt.Errorf("Gateway connection closed")
	}

	download := b.events.startDownload(account.ID)
	b.client.ReqAccountUpdates(true, account.ID)
	_, err := wait(ctx, b.client.Ctx(), b.events.errors, download.done)
	portfolio, ready := b.events.finishDownload()
	b.client.ReqAccountUpdates(false, account.ID)
	if err != nil {
		return domain.Portfolio{}, err
	}
	if !ready {
		return domain.Portfolio{}, fmt.Errorf("IBKR account data is temporarily unavailable")
	}
	return portfolio, nil
}

func (b *Broker) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.disconnect()
}

func (b *Broker) disconnect() error {
	if b.client == nil {
		return nil
	}
	client := b.client
	b.client, b.events = nil, nil
	return client.Disconnect()
}

func wait[T any](ctx, session context.Context, errors <-chan error, result <-chan T) (T, error) {
	var zero T
	select {
	case err := <-errors:
		return zero, err
	case <-session.Done():
		// Startup error messages can arrive just before Gateway closes the socket.
		select {
		case err := <-errors:
			return zero, err
		default:
			return zero, fmt.Errorf("Gateway connection closed")
		}
	case <-ctx.Done():
		return zero, ctx.Err()
	case value := <-result:
		return value, nil
	}
}
