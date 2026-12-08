package service

import (
	"context"
	"fmt"
	"time"

	"lenvest/internal/domain"
)

type Portfolio struct {
	Brokers []domain.Broker
}

func (s Portfolio) Refresh(ctx context.Context) (domain.Snapshot, error) {
	var snapshot domain.Snapshot
	for _, broker := range s.Brokers {
		accounts, err := broker.GetAccounts(ctx)
		if err != nil {
			return domain.Snapshot{}, fmt.Errorf("%s accounts: %w", broker.Name(), err)
		}
		for _, account := range accounts {
			portfolio, err := broker.GetPortfolio(ctx, account)
			if err != nil {
				return domain.Snapshot{}, fmt.Errorf("%s portfolio: %w", broker.Name(), err)
			}
			snapshot.Accounts = append(snapshot.Accounts, domain.AccountPortfolio{
				Broker: broker.Name(), Account: account, Portfolio: portfolio,
			})
		}
	}
	snapshot.FetchedAt = time.Now()
	return snapshot, nil
}
