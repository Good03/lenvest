// Package cli prints reports for the lenvest command-line subcommands.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"github.com/shopspring/decimal"

	"lenvest/internal/report"
)

// Formats lists the accepted output formats.
const Formats = "text or json"

// CheckFormat validates an output format name.
func CheckFormat(format string) error {
	if format != "text" && format != "json" {
		return fmt.Errorf("unknown format %q (use %s)", format, Formats)
	}
	return nil
}

func writeJSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// Summary prints the portfolio total, unrealized P/L and account values.
func Summary(w io.Writer, r report.Report, format string) error {
	if err := CheckFormat(format); err != nil {
		return err
	}
	r.History = nil
	accounts := make([]report.Account, len(r.Accounts))
	for i, account := range r.Accounts {
		account.Positions = nil
		accounts[i] = account
	}
	r.Accounts = accounts
	if format == "json" {
		return writeJSON(w, r)
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	label := "Portfolio value"
	if r.Partial {
		label = "Partial portfolio value"
	}
	total := "unavailable"
	if r.Total != nil {
		total = r.Total.StringFixed(2) + " " + r.Currency
	}
	fmt.Fprintf(tw, "%s\t%s\n", label, total)
	fmt.Fprintf(tw, "Unrealized P/L\t%s\n", unrealizedText(r))
	fmt.Fprintf(tw, "FX rates\t%s\n", ratesText(r))
	fmt.Fprintf(tw, "Updated\t%s\n", timeText(r.FetchedAt))
	if err := tw.Flush(); err != nil {
		return err
	}
	if len(r.Accounts) > 0 {
		fmt.Fprintln(w)
		tw = tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "ACCOUNT\tVALUE")
		for _, account := range r.Accounts {
			fmt.Fprintf(tw, "%s\t%s\n", accountName(account), moneyText(account.Total, account.Value))
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	return failuresText(w, r)
}

// Positions prints holdings, optionally only for accounts whose ID or name matches account.
func Positions(w io.Writer, r report.Report, account, format string) error {
	if err := CheckFormat(format); err != nil {
		return err
	}
	type row struct {
		Broker  string `json:"broker"`
		Account string `json:"account"`
		report.Position
	}
	var rows []row
	for _, a := range r.Accounts {
		if account != "" && !strings.EqualFold(account, a.ID) && !strings.EqualFold(account, a.Name) {
			continue
		}
		for _, position := range a.Positions {
			rows = append(rows, row{Broker: a.Broker, Account: accountName(a), Position: position})
		}
	}
	if format == "json" {
		if rows == nil {
			rows = []row{}
		}
		return writeJSON(w, rows)
	}

	if len(rows) == 0 {
		fmt.Fprintln(w, "No positions")
		return failuresText(w, r)
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ACCOUNT\tSYMBOL\tQTY\tPRICE\tAVG PRICE\tP/L")
	for _, row := range rows {
		symbol := clean(row.Symbol)
		if symbol == "" {
			symbol = clean(row.InstrumentID)
		}
		price := moneyText(row.Price, row.PriceValue)
		switch row.Direction {
		case 1:
			price += " ↑"
		case -1:
			price += " ↓"
		}
		pl := ""
		if row.Equity {
			pl = signedMoneyText(row.UnrealizedPL, row.UnrealizedPLValue)
		}
		avg := ""
		if row.AveragePrice != nil {
			avg = moneyText(row.AveragePrice, row.AveragePriceValue)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", row.Account, symbol, row.Quantity.String(), price, avg, pl)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	return failuresText(w, r)
}

// History prints saved portfolio values, oldest first.
func History(w io.Writer, points []report.HistoryPoint, currency, format string) error {
	if err := CheckFormat(format); err != nil {
		return err
	}
	if format == "json" {
		if points == nil {
			points = []report.HistoryPoint{}
		}
		return writeJSON(w, struct {
			Currency string                `json:"currency"`
			Points   []report.HistoryPoint `json:"points"`
		}{currency, points})
	}
	if len(points) == 0 {
		_, err := fmt.Fprintln(w, "No portfolio snapshots recorded yet")
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "TIME\tVALUE (%s)\n", currency)
	for _, point := range points {
		value := "unavailable"
		if point.Value != nil {
			value = point.Value.StringFixed(2)
		}
		fmt.Fprintf(tw, "%s\t%s\n", timeText(point.At), value)
	}
	return tw.Flush()
}

func unrealizedText(r report.Report) string {
	u := r.Unrealized
	switch {
	case u.Positions == 0:
		return "no stock or ETF positions"
	case u.Available == 0:
		return "unavailable"
	}
	text := signed(u.Amount) + " " + r.Currency
	if u.Partial() {
		text += fmt.Sprintf(" (partial, %d of %d positions)", u.Available, u.Positions)
	}
	return text
}

func ratesText(r report.Report) string {
	if r.RatesDate.IsZero() {
		return "fictional demo rates or unavailable"
	}
	return "Bank of Russia, " + r.RatesDate.Format("2006-01-02")
}

func failuresText(w io.Writer, r report.Report) error {
	for _, failure := range r.Failures {
		if _, err := fmt.Fprintf(w, "Warning: %s unavailable: %s\n", failure.Broker, clean(failure.Error)); err != nil {
			return err
		}
	}
	return nil
}

func timeText(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func accountName(account report.Account) string {
	name := clean(account.Name)
	if name == "" {
		name = clean(account.ID)
	}
	return clean(account.Broker) + " · " + name
}

// moneyText shows the converted value, or the native one marked as such when no rate exists.
func moneyText(original, converted *report.Money) string {
	switch {
	case original == nil:
		return "unavailable"
	case converted == nil:
		return withDecimals(original.Amount) + " " + clean(original.Currency) + " (native)"
	default:
		return amountText(converted.Amount) + " " + converted.Currency
	}
}

func signedMoneyText(original, converted *report.Money) string {
	switch {
	case original == nil:
		return "unavailable"
	case converted == nil:
		return signed(original.Amount) + " " + clean(original.Currency) + " (native)"
	default:
		return signed(converted.Amount) + " " + converted.Currency
	}
}

// amountText rounds converted amounts to six decimals, so small quotes stay readable.
func amountText(amount decimal.Decimal) string {
	rounded := amount.Round(6)
	if rounded.IsZero() && !amount.IsZero() {
		rounded = amount
	}
	return withDecimals(rounded)
}

// withDecimals shows the full amount with at least two decimals.
func withDecimals(amount decimal.Decimal) string {
	text := amount.String()
	if _, fraction, _ := strings.Cut(text, "."); len(fraction) < 2 {
		text = amount.StringFixed(2)
	}
	return text
}

func signed(amount decimal.Decimal) string {
	text := amount.StringFixed(2)
	if amount.Round(2).IsPositive() {
		return "+" + text
	}
	return text
}

func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s))
}
