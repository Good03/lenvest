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
	events.UpdatePortfolio(&ibapi.Contract{ConID: 3, Symbol: "STOCK", SecType: "STK", Currency: "USD"},
		ibapi.StringToDecimal("2"), 12, 0, 10, 0, 0, "paper-account")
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
	if len(p.Positions) != 3 || p.Positions[0].Price != nil {
		t.Fatalf("unknown quote was not retained as unavailable: %+v", p.Positions)
	}
	stock := p.Positions[1]
	if stock.AveragePrice == nil || stock.AveragePrice.Amount.String() != "10" || stock.UnrealizedPL.Amount.String() != "4" {
		t.Fatalf("unexpected stock cost basis: %+v", stock)
	}
	item := p.Positions[2]
	if item.Price == nil || item.Price.Currency != "EUR" || item.Price.Amount.String() != "40.2" || item.Quantity.String() != "3.125" {
		t.Fatalf("unexpected position: %+v", item)
	}
}
