package ibkr

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/scmhub/ibapi"
	"github.com/shopspring/decimal"

	"lenvest/internal/domain"
)

type callbacks struct {
	ibapi.Wrapper
	ready    chan struct{}
	accounts chan []string
	errors   chan error
	mu       sync.Mutex
	download *accountDownload
}

type accountDownload struct {
	id        string
	done      chan struct{}
	unready   bool
	total     *domain.Money
	positions map[string]domain.Position
}

func newCallbacks() *callbacks {
	return &callbacks{
		ready: make(chan struct{}, 1), accounts: make(chan []string, 1), errors: make(chan error, 1),
	}
}

func (c *callbacks) NextValidID(int64) { signal(c.ready, struct{}{}) }

func (c *callbacks) ManagedAccounts(accounts []string) {
	signal(c.accounts, slices.Clone(accounts))
}

func (c *callbacks) Error(_ int64, _ int64, code int64, _ string, _ string) {
	switch code {
	case 326:
		signal(c.errors, fmt.Errorf("client ID is already in use; choose another -ibkr-client-id"))
	case 321, 322, 501, 502, 503, 504, 507, 1100, 1300, 2100, 2101:
		signal(c.errors, fmt.Errorf("Gateway API error %d", code))
	}
}

func (c *callbacks) startDownload(id string) *accountDownload {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.download = &accountDownload{id: id, done: make(chan struct{}, 1), positions: make(map[string]domain.Position)}
	return c.download
}

func (c *callbacks) finishDownload() (domain.Portfolio, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.download
	c.download = nil
	portfolio := domain.Portfolio{Total: d.total}
	for _, holding := range d.positions {
		portfolio.Positions = append(portfolio.Positions, holding)
	}
	slices.SortFunc(portfolio.Positions, func(a, b domain.Position) int {
		if order := cmp.Compare(a.Symbol, b.Symbol); order != 0 {
			return order
		}
		return cmp.Compare(a.InstrumentID, b.InstrumentID)
	})
	return portfolio, !d.unready
}

func (c *callbacks) UpdateAccountValue(tag, value, currency, account string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.download
	if d == nil || d.id != account {
		return
	}
	switch strings.ToLower(tag) {
	case "accountready":
		d.unready = d.unready || strings.EqualFold(value, "false")
	case "netliquidation":
		currency = currencyCode(currency)
		amount, err := decimal.NewFromString(value)
		if currency != "" && err == nil {
			d.total = &domain.Money{Amount: amount, Currency: currency}
		}
	}
}

func (c *callbacks) UpdatePortfolio(contract *ibapi.Contract, quantity ibapi.Decimal, marketPrice, _, averageCost, _, _ float64, account string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.download
	if d == nil || d.id != account || contract == nil {
		return
	}
	units, err := decimal.NewFromString(quantity.String())
	if err != nil {
		return
	}
	symbol := contract.LocalSymbol
	if symbol == "" {
		symbol = contract.Symbol
	}
	id := strconv.FormatInt(contract.ConID, 10)
	if contract.ConID == 0 {
		id = strings.Join([]string{symbol, contract.SecType, contract.Exchange, contract.Currency}, "/")
	}
	if units.IsZero() {
		delete(d.positions, id)
		return
	}
	position := domain.Position{InstrumentID: id, Symbol: symbol, Quantity: units, Equity: contract.SecType == "STK"}
	if currency := currencyCode(contract.Currency); currency != "" && marketPrice != -1 &&
		marketPrice != ibapi.UNSET_FLOAT && !math.IsNaN(marketPrice) && !math.IsInf(marketPrice, 0) {
		position.Price = &domain.Money{Amount: decimal.NewFromFloat(marketPrice), Currency: currency}
		// Stock and ETF quotes and average costs are per share. Use signed
		// quantity so a falling price produces a gain on a short position.
		if position.Equity && marketPrice >= 0 && averageCost > 0 &&
			averageCost != ibapi.UNSET_FLOAT && !math.IsInf(averageCost, 0) {
			position.AveragePrice = &domain.Money{Amount: decimal.NewFromFloat(averageCost), Currency: currency}
			position.UnrealizedPL = &domain.Money{
				Amount: position.Price.Amount.Sub(decimal.NewFromFloat(averageCost)).Mul(units), Currency: currency,
			}
		}
	}
	d.positions[id] = position
}

func (c *callbacks) AccountDownloadEnd(account string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if d := c.download; d != nil && d.id == account {
		signal(d.done, struct{}{})
	}
}

func currencyCode(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if len(value) != 3 || strings.ContainsFunc(value, func(r rune) bool { return r < 'A' || r > 'Z' }) {
		return ""
	}
	return value
}

func signal[T any](ch chan<- T, value T) {
	select {
	case ch <- value:
	default:
	}
}
