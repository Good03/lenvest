package demo

import (
	"context"
	"fmt"

	"github.com/shopspring/decimal"
	"lenvest/internal/domain"
)

type Broker struct {
	name      string
	account   domain.Account
	portfolio domain.Portfolio
}

func Brokers() []domain.Broker {
	return []domain.Broker{
		Broker{
			name:    "IBKR",
			account: domain.Account{ID: "demo-ibkr", Name: "Global brokerage"},
			portfolio: domain.Portfolio{
				Total: money("10400", "EUR"),
				Positions: []domain.Position{
					position("VWCE", "26", "150", "EUR", "390"),
					position("AAPL", "18", "242.80", "USD", "-129.60"),
					position("MSFT", "6", "437.60", "USD", "285.60"),
				},
			},
		},
		Broker{
			name:    "T-Investments",
			account: domain.Account{ID: "demo-tinvest", Name: "Local brokerage"},
			portfolio: domain.Portfolio{
				Total: money("4050", "EUR"),
				Positions: []domain.Position{
					position("SBER", "760", "301.70", "RUB", "-5400"),
					position("LKOH", "24", "6938.50", "RUB", "6630"),
				},
			},
		},
	}
}

func (b Broker) Name() string { return b.name }

func (b Broker) GetAccounts(ctx context.Context) ([]domain.Account, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []domain.Account{b.account}, nil
}

func (b Broker) GetPortfolio(ctx context.Context, account domain.Account) (domain.Portfolio, error) {
	if err := ctx.Err(); err != nil {
		return domain.Portfolio{}, err
	}
	if account.ID != b.account.ID {
		return domain.Portfolio{}, fmt.Errorf("unknown demo account")
	}
	return b.portfolio, nil
}

func (Broker) Close() error { return nil }

func position(symbol, quantity, price, currency, gain string) domain.Position {
	return domain.Position{
		InstrumentID: symbol, Symbol: symbol,
		Quantity: decimal.RequireFromString(quantity), Price: money(price, currency),
		Equity: true, UnrealizedPL: money(gain, currency),
	}
}

func money(amount, currency string) *domain.Money {
	return &domain.Money{Amount: decimal.RequireFromString(amount), Currency: currency}
}
