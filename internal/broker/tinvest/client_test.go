package tinvest

import (
	"testing"

	pb "github.com/russianinvestments/invest-api-go-sdk/proto"
)

func TestMapPortfolioPreservesDecimalValuesAndCurrencies(t *testing.T) {
	portfolio := mapPortfolio(&pb.PortfolioResponse{
		TotalAmountPortfolio: &pb.MoneyValue{Currency: "rub", Units: 100, Nano: 123456789},
		Positions: []*pb.PortfolioPosition{
			{
				Figi: "FIGI", Ticker: "SAMPLE",
				Quantity:     &pb.Quotation{Units: -2, Nano: -1},
				CurrentPrice: &pb.MoneyValue{Currency: "usd", Units: 15, Nano: 1},
			},
			{InstrumentUid: "unpriced", Quantity: &pb.Quotation{Units: 1}},
		},
	})
	if portfolio.Total == nil || portfolio.Total.Currency != "RUB" || portfolio.Total.Amount.String() != "100.123456789" {
		t.Fatalf("unexpected total: %+v", portfolio.Total)
	}
	if len(portfolio.Positions) != 2 {
		t.Fatalf("got %d positions, want 2", len(portfolio.Positions))
	}
	position := portfolio.Positions[0]
	if position.InstrumentID != "FIGI" || position.Symbol != "SAMPLE" || position.Quantity.String() != "-2.000000001" {
		t.Fatalf("unexpected position: %+v", position)
	}
	if position.Price == nil || position.Price.Currency != "USD" || position.Price.Amount.String() != "15.000000001" {
		t.Fatalf("unexpected price: %+v", position.Price)
	}
	if portfolio.Positions[1].Price != nil || mapPortfolio(&pb.PortfolioResponse{}).Total != nil {
		t.Fatal("missing values should stay unavailable")
	}
}
