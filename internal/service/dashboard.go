package service

import (
	"context"
	"time"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
)

// HistoryLimit is how many of the latest samples a refresh returns.
const HistoryLimit = 120

type HistoryStore interface {
	Append(ctx context.Context, sample history.Sample) error
	// Recent returns up to limit of the latest samples, oldest first.
	Recent(ctx context.Context, limit int) ([]history.Sample, error)
}

type Dashboard struct {
	Portfolio Portfolio
	Rates     func(context.Context) (fx.Rates, error)
	History   HistoryStore
	// MinRecordInterval skips saving a sample while the latest saved one is
	// newer than this. Zero saves a sample on every refresh.
	MinRecordInterval time.Duration
}

type DashboardData struct {
	Snapshot   domain.Snapshot
	Rates      fx.Rates
	RatesErr   error
	History    []history.Sample
	HistoryErr error
}

func (d Dashboard) Refresh(ctx context.Context) (DashboardData, error) {
	type rateResult struct {
		rates fx.Rates
		err   error
	}
	rateResults := make(chan rateResult, 1)
	go func() {
		rates, err := d.Rates(ctx)
		rateResults <- rateResult{rates, err}
	}()

	snapshot, err := d.Portfolio.Refresh(ctx)
	rates := <-rateResults
	data := DashboardData{Snapshot: snapshot, Rates: rates.rates, RatesErr: rates.err}
	historyCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	data.History, data.HistoryErr = d.record(historyCtx, valuation(snapshot, rates.rates))
	return data, err
}

func (d Dashboard) record(ctx context.Context, sample *history.Sample) ([]history.Sample, error) {
	samples, err := d.History.Recent(ctx, HistoryLimit)
	if err != nil || sample == nil {
		return samples, err
	}
	if n := len(samples); n > 0 && sample.At.Sub(samples[n-1].At) < d.MinRecordInterval {
		return samples, nil
	}
	if err := d.History.Append(ctx, *sample); err != nil {
		return samples, err
	}
	return d.History.Recent(ctx, HistoryLimit)
}

func valuation(snapshot domain.Snapshot, rates fx.Rates) *history.Sample {
	if len(snapshot.Accounts) == 0 {
		return nil
	}
	sample := &history.Sample{At: snapshot.FetchedAt, Rates: rates}
	for _, account := range snapshot.Accounts {
		if account.Total != nil {
			sample.Totals = append(sample.Totals, *account.Total)
		}
		for _, position := range account.Positions {
			if position.Equity && position.Price != nil && position.InstrumentID != "" {
				sample.Quotes = append(sample.Quotes, history.Quote{
					Key: history.QuoteKey(account, position), Price: *position.Price,
				})
			}
		}
	}
	// A total from only some accounts or brokers would show as a drop in the chart.
	if len(sample.Totals) != len(snapshot.Accounts) || len(snapshot.Failures) > 0 {
		sample.Totals = nil
		if len(sample.Quotes) == 0 {
			return nil
		}
	}
	return sample
}
