package fx

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"lenvest/internal/domain"
)

func TestDailyRatesNormalizeNominalAndConvertThroughRUB(t *testing.T) {
	feed := `<?xml version="1.0" encoding="windows-1251"?>
<ValCurs Date="08.12.2026">
  <Valute><CharCode>EUR</CharCode><Nominal>100</Nominal><Value>9000,00</Value></Valute>
  <Valute><CharCode>USD</CharCode><Nominal>1</Nominal><Value>75,00</Value></Valute>
</ValCurs>`
	rates, err := decodeDailyRates(strings.NewReader(feed))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ from, to, target string }{
		{"EUR", "USD", "120"}, {"USD", "EUR", "83.333333333333333333"},
		{"RUB", "EUR", "1.111111111111111111"}, {"USD", "RUB", "7500"}, {"USD", "USD", "100"},
	} {
		got := rates.Convert(&domain.Money{Amount: decimal.NewFromInt(100), Currency: tc.from}, tc.to)
		if got == nil || got.Currency != tc.to || got.Amount.String() != tc.target {
			t.Errorf("%s to %s: got %+v, want %s", tc.from, tc.to, got, tc.target)
		}
	}
	if rates.Date.Format("2006-01-02") != "2026-12-08" {
		t.Errorf("unexpected rate date: %s", rates.Date)
	}
	if rates.Convert(&domain.Money{Amount: decimal.NewFromInt(100), Currency: "XYZ"}, "EUR") != nil {
		t.Error("invented a rate for an unknown currency")
	}
}
