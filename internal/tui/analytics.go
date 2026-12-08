package tui

import (
	"charm.land/lipgloss/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/shopspring/decimal"
	"strings"

	"lenvest/internal/domain"
	"lenvest/internal/history"
)

type priorQuotes map[[2]string]decimal.Decimal

func (m Model) previousQuotes() priorQuotes {
	previous := make(priorQuotes)
	for _, sample := range m.history {
		if !sample.At.Before(m.snapshot.FetchedAt) {
			continue
		}
		for _, quote := range sample.Quotes {
			if quote.Price.Amount.IsPositive() {
				previous[[2]string{quote.Key, quote.Price.Currency}] = quote.Price.Amount
			}
		}
	}
	return previous
}

func (m Model) unrealizedSummary() []string {
	var gains decimal.Decimal
	var count, available int
	currency := m.currency()
	for _, account := range m.snapshot.Accounts {
		for _, position := range account.Positions {
			if !position.Equity {
				continue
			}
			count++
			if pl := m.rates.Convert(position.UnrealizedPL, currency); pl != nil {
				gains = gains.Add(pl.Amount)
				available++
			}
		}
	}
	lines := []string{m.styles.section.Render("Estimated unrealized P/L · Stocks and ETFs")}
	switch {
	case count == 0:
		return append(lines, m.styles.muted.Render("  No open stock or ETF positions"))
	case available == 0:
		return append(lines, m.styles.muted.Render("  Unavailable in "+currency))
	default:
		total := m.styles.forSign(gains.Sign()).Render(signed(gains) + " " + currency)
		if available != count {
			total += m.styles.muted.Render(fmt.Sprintf(" · partial (%d/%d positions)", available, count))
		}
		return append(lines, "  "+total)
	}
}

func (m Model) positionRows(account domain.AccountPortfolio, position domain.Position, previous priorQuotes) []string {
	symbol := clean(position.Symbol)
	if symbol == "" {
		symbol = clean(position.InstrumentID)
	}
	if symbol == "" {
		symbol = "Unknown"
	}
	symbol = ansi.Truncate(symbol, 14, "…")
	symbolStyle := m.styles.text
	currency := m.currency()
	price := m.styles.text.Render(moneyText(position.Price, m.rates.Convert(position.Price, currency), true))
	gain := ""
	if position.Equity {
		original := position.UnrealizedPL
		gain = m.styles.muted.Render("P/L unavailable")
		if original != nil {
			value := m.rates.Convert(original, currency)
			native := value == nil
			if native {
				value = original
			}
			symbolStyle = m.styles.forSign(original.Amount.Sign())
			gain = m.styles.text.Render("P/L ") + symbolStyle.Render(signed(value.Amount)+" "+clean(value.Currency))
			if native {
				gain += m.styles.muted.Render(" (native)")
			}
		}

		switch previous.priceDirection(account, position) {
		case 1:
			price += " " + m.styles.rising.Render("↑")
		case -1:
			price += " " + m.styles.falling.Render("↓")
		}
	}

	width := min(m.width, 104)
	symbolText := "  " + symbolStyle.Render(symbol)
	quantity := "Qty " + position.Quantity.String()
	separator := m.styles.text.Render("  ·  ")
	row := symbolText + m.styles.text.Render(strings.Repeat(" ", 14-ansi.StringWidth(symbol))+"  "+quantity) + separator + price
	if gain != "" && ansi.StringWidth(row+separator+gain) <= width {
		return []string{row + separator + gain}
	}

	rows := []string{row}
	if ansi.StringWidth(row) > width {
		rows = []string{symbolText + m.styles.text.Render(" · "+quantity), m.styles.text.Render("    Price ") + price}
	}
	if gain != "" {
		rows = append(rows, "    "+gain)
	}
	return rows
}

func (q priorQuotes) priceDirection(account domain.AccountPortfolio, position domain.Position) int {
	price := position.Price
	if price == nil || price.Amount.IsNegative() || position.InstrumentID == "" {
		return 0
	}
	prior, ok := q[[2]string{history.QuoteKey(account, position), price.Currency}]
	if !ok {
		return 0
	}
	return price.Amount.Cmp(prior)
}

func (s styles) forSign(sign int) lipgloss.Style {
	switch sign {
	case 1:
		return s.rising
	case -1:
		return s.falling
	default:
		return s.text
	}
}

func signed(amount decimal.Decimal) string {
	rounded := amount.Round(2)
	if rounded.IsZero() && !amount.IsZero() {
		if amount.IsPositive() {
			return "+<0.01"
		}
		return "−<0.01"
	}
	text := rounded.StringFixed(2)
	if rounded.IsPositive() {
		return "+" + text
	}
	return text
}
