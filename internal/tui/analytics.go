package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/shopspring/decimal"

	"lenvest/internal/report"
)

func (m Model) unrealizedSummary() []string {
	unrealized := m.report.Unrealized
	currency := m.report.Currency
	lines := []string{m.styles.section.Render("Estimated unrealized P/L · Stocks and ETFs")}
	switch {
	case unrealized.Positions == 0:
		return append(lines, m.styles.muted.Render("  No open stock or ETF positions"))
	case unrealized.Available == 0:
		return append(lines, m.styles.muted.Render("  Unavailable in "+currency))
	default:
		total := m.styles.forSign(unrealized.Amount.Sign()).Render(signed(unrealized.Amount) + " " + currency)
		if unrealized.Partial() {
			total += m.styles.muted.Render(fmt.Sprintf(" · partial (%d/%d positions)", unrealized.Available, unrealized.Positions))
		}
		return append(lines, "  "+total)
	}
}

func (m Model) positionRows(position report.Position) []string {
	symbol := clean(position.Symbol)
	if symbol == "" {
		symbol = clean(position.InstrumentID)
	}
	if symbol == "" {
		symbol = "Unknown"
	}
	symbol = ansi.Truncate(symbol, 14, "…")
	symbolStyle := m.styles.text
	price := m.styles.text.Render(moneyText(position.Price, position.PriceValue, true))
	gain := ""
	if position.Equity {
		gain = m.styles.muted.Render("P/L unavailable")
		if original := position.UnrealizedPL; original != nil {
			value := position.UnrealizedPLValue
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

		switch position.Direction {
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
