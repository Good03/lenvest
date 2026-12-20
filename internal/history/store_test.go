package history

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"lenvest/internal/domain"
	"lenvest/internal/fx"
)

func TestStoreReloadsChronologicalSamplesWithTheirOwnRates(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "sample history #1.sqlite")
	at := time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC)
	sample := func(at time.Time, rate int64) Sample {
		return Sample{
			At:     at,
			Totals: []domain.Money{{Amount: decimal.NewFromInt(90), Currency: "RUB"}},
			Rates: fx.Rates{RublesPerUnit: map[string]decimal.Decimal{
				"RUB": decimal.NewFromInt(1), "EUR": decimal.NewFromInt(rate),
			}},
		}
	}
	store := NewStore(path)
	for _, value := range []Sample{sample(at.Add(time.Hour), 90), sample(at, 100), sample(at, 45)} {
		if err := store.Append(ctx, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened := NewStore(path)
	defer reopened.Close()
	stored, err := reopened.Recent(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored) != 2 || !stored[0].At.Equal(at) {
		t.Fatalf("unexpected order or duplicate samples: %+v", stored)
	}
	for i, want := range []string{"0.9", "1"} {
		value, ok := stored[i].Value("EUR")
		if !ok || value.String() != want {
			t.Errorf("snapshot %d: got %s, %v, want %s", i, value, ok, want)
		}
	}
	if latest, err := reopened.Recent(ctx, 1); err != nil || len(latest) != 1 || !latest[0].At.Equal(at.Add(time.Hour)) {
		t.Errorf("limit 1 did not return the newest sample: %+v, %v", latest, err)
	}
}
