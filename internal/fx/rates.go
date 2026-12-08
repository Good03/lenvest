package fx

import (
	"time"

	"github.com/shopspring/decimal"
	"lenvest/internal/domain"
)

type Rates struct {
	Date          time.Time
	RublesPerUnit map[string]decimal.Decimal
}

func (r Rates) Convert(value *domain.Money, currency string) *domain.Money {
	if value == nil {
		return nil
	}
	if value.Currency == currency {
		return value
	}
	from, to := r.RublesPerUnit[value.Currency], r.RublesPerUnit[currency]
	if !from.IsPositive() || !to.IsPositive() {
		return nil
	}
	return &domain.Money{Currency: currency, Amount: value.Amount.Mul(from).DivRound(to, 18)}
}
