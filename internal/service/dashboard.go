package service

import (
	"context"
	"time"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
)

type Dashboard struct {
	Portfolio     Portfolio
	Rates         func(context.Context) (fx.Rates, error)
	RecordHistory func(context.Context, *history.Sample) ([]history.Sample, error)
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
	data.History, data.HistoryErr = d.RecordHistory(historyCtx, valuation(snapshot, rates.rates))
	return data, err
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
	if len(sample.Totals) != len(snapshot.Accounts) {
		sample.Totals = nil
		if len(sample.Quotes) == 0 {
			return nil
		}
	}
	return sample
}
