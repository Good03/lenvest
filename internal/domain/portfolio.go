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

type Snapshot struct {
	Accounts  []AccountPortfolio
	FetchedAt time.Time
}
