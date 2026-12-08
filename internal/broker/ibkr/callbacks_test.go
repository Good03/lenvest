package ibkr

import (
	"testing"

	"github.com/scmhub/ibapi"
)

func TestAccountDownloadKeepsAccountValuesAndPositionCurrencies(t *testing.T) {
	events := newCallbacks()
	download := events.startDownload("paper-account")
	events.UpdateAccountValue("NetLiquidation", "100.25", "USD", "paper-account")
	events.UpdateAccountValue("NetLiquidation", "750", "BASE", "paper-account")
	events.UpdateAccountValue("NetLiquidation", "950", "USD", "other-account")
	events.UpdatePortfolio(&ibapi.Contract{ConID: 1, Symbol: "TEST", Currency: "EUR"},
		ibapi.StringToDecimal("3.125"), 40.2, 0, 0, 0, 0, "paper-account")
	events.UpdatePortfolio(&ibapi.Contract{ConID: 2, Symbol: "NOPRICE", Currency: "USD"},
		ibapi.StringToDecimal("1"), -1, 0, 0, 0, 0, "paper-account")
	events.AccountDownloadEnd("other-account")
	if len(download.done) != 0 {
		t.Fatal("download ended on an unrelated account")
	}
	events.AccountDownloadEnd("paper-account")
	if len(download.done) != 1 {
		t.Fatal("download completion missing")
	}
	p, ready := events.finishDownload()
	if !ready || p.Total == nil || p.Total.Currency != "USD" || p.Total.Amount.String() != "100.25" {
		t.Fatalf("unexpected account total: %+v", p.Total)
	}
	if len(p.Positions) != 2 || p.Positions[0].Price != nil {
		t.Fatalf("unknown quote was not retained as unavailable: %+v", p.Positions)
	}
	item := p.Positions[1]
	if item.Price == nil || item.Price.Currency != "EUR" || item.Price.Amount.String() != "40.2" || item.Quantity.String() != "3.125" {
		t.Fatalf("unexpected position: %+v", item)
	}
}
