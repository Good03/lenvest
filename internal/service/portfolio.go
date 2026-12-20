package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"lenvest/internal/domain"
)

type Portfolio struct {
	Brokers []domain.Broker
}

// Refresh reads every broker in parallel. A broker that fails is listed in
// the snapshot's Failures and the others are kept; Refresh returns an error
// only when every broker fails.
func (s Portfolio) Refresh(ctx context.Context) (domain.Snapshot, error) {
	type result struct {
		accounts []domain.AccountPortfolio
		err      error
	}
	results := make([]result, len(s.Brokers))
	var wg sync.WaitGroup
	for i, broker := range s.Brokers {
		wg.Go(func() {
			results[i].accounts, results[i].err = read(ctx, broker)
		})
	}
	wg.Wait()

	var snapshot domain.Snapshot
	var errs []error
	for i, result := range results {
		if result.err != nil {
			errs = append(errs, result.err)
			snapshot.Failures = append(snapshot.Failures, domain.Failure{Broker: s.Brokers[i].Name(), Err: result.err})
			continue
		}
		snapshot.Accounts = append(snapshot.Accounts, result.accounts...)
	}
	if len(s.Brokers) > 0 && len(errs) == len(s.Brokers) {
		return domain.Snapshot{}, errors.Join(errs...)
	}
	snapshot.FetchedAt = time.Now()
	return snapshot, nil
}

func read(ctx context.Context, broker domain.Broker) ([]domain.AccountPortfolio, error) {
	accounts, err := broker.GetAccounts(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s accounts: %w", broker.Name(), err)
	}
	var portfolios []domain.AccountPortfolio
	for _, account := range accounts {
		portfolio, err := broker.GetPortfolio(ctx, account)
		if err != nil {
			return nil, fmt.Errorf("%s portfolio: %w", broker.Name(), err)
		}
		portfolios = append(portfolios, domain.AccountPortfolio{
			Broker: broker.Name(), Account: account, Portfolio: portfolio,
		})
	}
	return portfolios, nil
}
