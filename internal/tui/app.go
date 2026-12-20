package tui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/shopspring/decimal"

	"lenvest/internal/domain"
	"lenvest/internal/fx"
	"lenvest/internal/history"
	"lenvest/internal/report"
	"lenvest/internal/service"
)

type tab int

const (
	overview tab = iota
	positions
	historyTab
	tabCount
)

var reportingCurrencies = [...]string{"EUR", "USD", "RUB"}

type refreshResult struct {
	data service.DashboardData
	err  error
}

type Model struct {
	ctx                                        context.Context
	fetch                                      func(context.Context) (service.DashboardData, error)
	source                                     string
	styles                                     styles
	tab                                        tab
	width, height, offset                      int
	loading                                    bool
	err                                        error
	snapshot                                   domain.Snapshot
	rates                                      fx.Rates
	ratesErr, historyErr                       error
	history                                    []history.Sample
	currencyIndex                              int
	report                                     report.Report
	overviewLines, positionLines, historyLines []string
}

func New(ctx context.Context, fetch func(context.Context) (service.DashboardData, error), source string) Model {
	return Model{ctx: ctx, fetch: fetch, source: source, styles: newStyles(true), width: 80, height: 24, loading: true}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.refresh)
}

func (m Model) refresh() tea.Msg {
	ctx, cancel := context.WithTimeout(m.ctx, 20*time.Second)
	defer cancel()
	data, err := m.fetch(ctx)
	return refreshResult{data: data, err: err}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.BackgroundColorMsg:
		m.styles = newStyles(msg.IsDark())
		m.rebuild()
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.rebuild()
	case refreshResult:
		m.loading, m.err = false, msg.err
		if msg.err == nil {
			m.snapshot = msg.data.Snapshot
		}
		m.ratesErr, m.historyErr = msg.data.RatesErr, msg.data.HistoryErr
		if m.ratesErr == nil {
			m.rates = msg.data.Rates
		}
		if m.historyErr == nil {
			m.history = msg.data.History
		}
		m.rebuild()
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return m, tea.Quit
		case "1":
			m.selectTab(overview)
		case "2":
			m.selectTab(positions)
		case "3":
			m.selectTab(historyTab)
		case "tab":
			m.selectTab((m.tab + 1) % tabCount)
		case "shift+tab":
			m.selectTab((m.tab + tabCount - 1) % tabCount)
		case "c":
			m.currencyIndex = (m.currencyIndex + 1) % len(reportingCurrencies)
			m.rebuild()
		case "up", "k":
			m.offset--
		case "down", "j":
			m.offset++
		case "pgup":
			m.offset -= m.pageSize()
		case "pgdown":
			m.offset += m.pageSize()
		case "r":
			if !m.loading {
				m.loading = true
				m.err = nil
				return m, m.refresh
			}
		}
	}
	m.offset = min(max(0, m.offset), max(0, len(m.lines())-m.pageSize()))
	return m, nil
}

func (m *Model) selectTab(next tab) {
	if m.tab != next {
		m.tab, m.offset = next, 0
	}
}

func (m Model) pageSize() int { return max(1, m.height-8) }

func (m Model) currency() string { return reportingCurrencies[m.currencyIndex] }

func (m Model) lines() []string {
	switch m.tab {
	case positions:
		return m.positionLines
	case historyTab:
		return m.historyLines
	default:
		return m.overviewLines
	}
}

func (m Model) View() tea.View {
	width := max(1, min(m.width, 104))
	tabLabel := func(label string, id tab) string {
		if m.tab == id {
			return m.styles.selected.Render("[" + label + "]")
		}
		return m.styles.muted.Render(" " + label + " ")
	}
	header := m.styles.title.Render("Lenvest") + "  " + m.styles.muted.Render(m.source)
	tabs := tabLabel("1 Overview", overview) + " " + tabLabel("2 Positions", positions) + " " + tabLabel("3 History", historyTab)
	currencyLabels := []string{m.styles.muted.Render("Currency (c)")}
	for _, currency := range reportingCurrencies {
		label := " " + currency + " "
		if currency == m.currency() {
			currencyLabels = append(currencyLabels, m.styles.selected.Render("["+currency+"]"))
		} else {
			currencyLabels = append(currencyLabels, m.styles.muted.Render(label))
		}
	}
	lines := []string{header, tabs, strings.Join(currencyLabels, " "), ""}
	content := m.lines()
	end := min(len(content), m.offset+m.pageSize())
	for _, line := range content[m.offset:end] {
		if m.tab != historyTab {
			lines = append(lines, line)
		} else if strings.HasPrefix(line, "  ") {
			lines = append(lines, m.styles.text.Render(line))
		} else {
			lines = append(lines, m.styles.section.Render(line))
		}
	}
	if len(content) == 0 && !m.loading && m.err != nil {
		lines = append(lines, m.styles.muted.Render("No portfolio loaded."))
	}
	statusText := m.styles.muted.Render("Loading portfolio…")
	switch {
	case m.loading:
	case m.err != nil:
		label := "Refresh failed"
		if !m.snapshot.FetchedAt.IsZero() {
			label += " · showing " + m.snapshot.FetchedAt.Format("15:04:05")
		}
		statusText = m.styles.warning.Render(label + " · " + m.err.Error())
	case len(m.report.Failures) > 0:
		parts := []string{"Updated " + m.snapshot.FetchedAt.Format("15:04:05")}
		for _, failure := range m.report.Failures {
			parts = append(parts, failure.Broker+" unavailable: "+clean(failure.Error))
		}
		statusText = m.styles.warning.Render(strings.Join(parts, " · "))
	case !m.snapshot.FetchedAt.IsZero():
		statusText = m.styles.muted.Render("Updated " + m.snapshot.FetchedAt.Format("15:04:05"))
	}
	help := "Tab switch   ↑↓ scroll   r refresh   q quit"
	if len(content) > m.pageSize() {
		help += fmt.Sprintf("   %d–%d of %d", m.offset+1, end, len(content))
	}
	lines = append(lines, "", statusText, m.rateStatus(), m.styles.muted.Render(help))
	if m.height < len(lines) {
		lines = append([]string{statusText}, lines[:max(0, m.height-1)]...)
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "")
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	return view
}

func (m Model) rateStatus() string {
	if m.ratesErr != nil {
		if m.rates.Date.IsZero() {
			return m.styles.warning.Render("FX unavailable · amounts may be shown in native currency")
		}
		return m.styles.warning.Render("FX refresh failed · using " + m.rates.Date.Format("02 Jan 2006"))
	}
	if m.rates.Date.IsZero() {
		if len(m.rates.RublesPerUnit) == 0 {
			return m.styles.muted.Render("FX loading…")
		}
		return m.styles.muted.Render("FX · fictional demo rates")
	}
	return m.styles.muted.Render("FX · Bank of Russia · " + m.rates.Date.Format("02 Jan 2006"))
}

func (m *Model) rebuild() {
	m.report = report.Build(report.Input{Snapshot: m.snapshot, Rates: m.rates, History: m.history}, m.currency())
	m.historyLines = m.buildHistory()
	m.overviewLines, m.positionLines = nil, nil
	if m.snapshot.FetchedAt.IsZero() {
		return
	}
	if len(m.report.Accounts) == 0 {
		m.overviewLines = []string{m.styles.section.Render("No open brokerage accounts")}
		m.positionLines = []string{m.styles.section.Render("No positions")}
		return
	}

	currency := m.report.Currency
	heading := "Portfolio value in " + currency
	if m.report.Partial {
		heading = "Partial portfolio value in " + currency
	}
	m.overviewLines = append(m.overviewLines, m.styles.section.Render(heading))
	if m.report.Total == nil {
		m.overviewLines = append(m.overviewLines, m.styles.text.Render("  Unavailable"))
	} else {
		m.overviewLines = append(m.overviewLines, m.styles.text.Render("  "+m.report.Total.StringFixed(2)+" "+currency))
	}
	m.overviewLines = append(m.overviewLines, "")
	m.overviewLines = append(m.overviewLines, m.unrealizedSummary()...)
	m.overviewLines = append(m.overviewLines, "", m.styles.section.Render("Accounts"))
	for _, account := range m.report.Accounts {
		name := accountName(account)
		display := moneyText(account.Total, account.Value, false)
		m.overviewLines = append(m.overviewLines, m.styles.text.Render("  "+display+" · "+name))
		if len(account.Positions) == 0 {
			continue
		}
		if len(m.positionLines) > 0 {
			m.positionLines = append(m.positionLines, "")
		}
		m.positionLines = append(m.positionLines, m.styles.section.Render(name))
		for _, position := range account.Positions {
			m.positionLines = append(m.positionLines, m.positionRows(position)...)
		}
	}
	if len(m.positionLines) == 0 {
		m.positionLines = []string{m.styles.section.Render("No positions")}
	}
}

func accountName(account report.Account) string {
	name := clean(account.Name)
	if name == "" {
		name = clean(account.ID)
	}
	return account.Broker + " · " + name
}

func moneyText(original, converted *report.Money, quote bool) string {
	if original == nil {
		return "Unavailable"
	}
	if converted == nil {
		return moneyWithCurrency(original.Amount, original.Currency) + " (native)"
	}
	if !quote {
		return converted.Amount.StringFixed(2) + " " + converted.Currency
	}
	amount := converted.Amount
	if converted.Currency != original.Currency {
		amount = amount.Round(6)
		if amount.IsZero() && !converted.Amount.IsZero() {
			amount = converted.Amount
		}
	}
	return moneyWithCurrency(amount, converted.Currency)
}

func moneyWithCurrency(amount decimal.Decimal, currency string) string {
	formatted := amount.String()
	_, fraction, _ := strings.Cut(formatted, ".")
	if len(fraction) < 2 {
		formatted = amount.StringFixed(2)
	}
	return formatted + " " + clean(currency)
}

func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029' {
			return -1
		}
		return r
	}, s))
}
