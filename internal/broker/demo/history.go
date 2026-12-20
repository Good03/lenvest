package demo

import (
	"context"
	"sync"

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

// History is an in-memory store that invents fictional earlier samples
// around the latest one, so the demo chart and price arrows have data.
type History struct {
	mu     sync.Mutex
	latest *history.Sample
}

func (h *History) Append(_ context.Context, sample history.Sample) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.latest = &sample
	return nil
}

func (h *History) Recent(_ context.Context, limit int) ([]history.Sample, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.latest == nil {
		return nil, nil
	}
	latest := *h.latest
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
	samples = append(samples, latest)
	return samples[max(0, len(samples)-limit):], nil
}
