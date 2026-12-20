package domain

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
)

type Broker interface {
	Name() string
	GetAccounts(ctx context.Context) ([]Account, error)
	GetPortfolio(ctx context.Context, account Account) (Portfolio, error)
	Close() error
}

type Money struct {
	Amount   decimal.Decimal
	Currency string
}

type Account struct {
	ID   string
	Name string
}

type Position struct {
	InstrumentID string
	Symbol       string
	Quantity     decimal.Decimal
	Price        *Money
	// AveragePrice is the average cost per unit, set for stock and ETF positions when the broker reports it.
	AveragePrice *Money
	Equity       bool
	UnrealizedPL *Money
}

type Portfolio struct {
	Total     *Money
	Positions []Position
}

type AccountPortfolio struct {
	Broker  string
	Account Account
	Portfolio
}

// Failure records a broker whose data is missing from a snapshot.
type Failure struct {
	Broker string
	Err    error
}

type Snapshot struct {
	Accounts []AccountPortfolio
	// Failures lists brokers that could not be read; the snapshot holds the others.
	Failures  []Failure
	FetchedAt time.Time
}
