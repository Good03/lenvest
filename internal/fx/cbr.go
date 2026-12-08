package fx

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"golang.org/x/text/encoding/charmap"
)

const dailyRatesURL = "https://www.cbr.ru/scripts/XML_daily.asp"

func BankOfRussia(ctx context.Context) (Rates, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dailyRatesURL, nil)
	if err != nil {
		return Rates{}, err
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return Rates{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Rates{}, fmt.Errorf("exchange-rate feed: HTTP %d", response.StatusCode)
	}
	return decodeDailyRates(io.LimitReader(response.Body, 1<<20))
}

func decodeDailyRates(reader io.Reader) (Rates, error) {
	var feed struct {
		XMLName xml.Name `xml:"ValCurs"`
		Date    string   `xml:"Date,attr"`
		Quotes  []struct {
			Code    string `xml:"CharCode"`
			Nominal int64  `xml:"Nominal"`
			Value   string `xml:"Value"`
		} `xml:"Valute"`
	}
	decoder := xml.NewDecoder(reader)
	decoder.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		if strings.EqualFold(charset, "windows-1251") {
			return charmap.Windows1251.NewDecoder().Reader(input), nil
		}
		return nil, fmt.Errorf("unsupported rate-feed encoding %q", charset)
	}
	if err := decoder.Decode(&feed); err != nil {
		return Rates{}, err
	}
	date, err := time.Parse("02.01.2006", feed.Date)
	if err != nil {
		return Rates{}, err
	}
	rates := Rates{Date: date, RublesPerUnit: map[string]decimal.Decimal{"RUB": decimal.NewFromInt(1)}}
	for _, quote := range feed.Quotes {
		code := strings.TrimSpace(quote.Code)
		value, err := decimal.NewFromString(strings.ReplaceAll(strings.TrimSpace(quote.Value), ",", "."))
		if err != nil || !value.IsPositive() || quote.Nominal < 1 || len(code) != 3 || code == "RUB" {
			continue
		}
		rates.RublesPerUnit[code] = value.DivRound(decimal.NewFromInt(quote.Nominal), 18)
	}
	if !rates.RublesPerUnit["EUR"].IsPositive() || !rates.RublesPerUnit["USD"].IsPositive() {
		return Rates{}, fmt.Errorf("exchange-rate feed is missing EUR or USD")
	}
	return rates, nil
}
