package demo

import (
	"context"

	"github.com/shopspring/decimal"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
)

func Rates(context.Context) (fx.Rates, error) {
	return fx.Rates{RublesPerUnit: map[string]decimal.Decimal{
		"EUR": decimal.NewFromInt(90),
		"USD": decimal.NewFromInt(83),
		"RUB": decimal.NewFromInt(1),
	}}, nil
}

func History(_ context.Context, latest *history.Sample) ([]history.Sample, error) {
	if latest == nil {
		return nil, nil
	}
	values := []int64{12920, 13050, 13026, 13290, 13100, 13470, 13560, 13425, 13715, 13840, 13760, 14020, 14370, 14180, 14320}
	samples := make([]history.Sample, 0, len(values)+1)
	for i, value := range values {
		samples = append(samples, history.Sample{
			At:     latest.At.AddDate(0, 0, i-len(values)),
			Totals: []domain.Money{{Amount: decimal.NewFromInt(value), Currency: "EUR"}},
			Rates:  latest.Rates,
		})
	}
	previous := &samples[len(samples)-1]
	for i, quote := range latest.Quotes {
		factor := "0.98"
		if i%2 == 1 {
			factor = "1.03"
		}
		quote.Price.Amount = quote.Price.Amount.Mul(decimal.RequireFromString(factor))
		previous.Quotes = append(previous.Quotes, quote)
	}
	return append(samples, *latest), nil
}
