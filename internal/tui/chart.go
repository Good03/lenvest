package tui

import (
	"fmt"
	"strings"

	"time"

	"github.com/shopspring/decimal"
)

func (m Model) buildHistory() []string {
	currency := m.report.Currency
	lines := []string{"Portfolio value over time · " + currency}
	if m.historyErr != nil {
		lines = append(lines, "  History storage unavailable")
	}
	if len(m.report.History) == 0 {
		if m.loading {
			return lines
		}
		return append(lines, "  No portfolio snapshots recorded yet")
	}

	type point struct {
		at    time.Time
		value decimal.Decimal
	}
	var points []point
	for _, sample := range m.report.History {
		if sample.Value != nil {
			points = append(points, point{sample.At, *sample.Value})
		}
	}
	if len(points) == 0 {
		return append(lines, "  No saved values in "+currency)
	}

	last := points[len(points)-1]
	lines = append(lines, "  Latest  "+last.value.StringFixed(2)+" "+currency+" · "+last.at.Local().Format("02 Jan, 15:04"))
	if len(points) != len(m.report.History) {
		lines = append(lines, fmt.Sprintf("  %d snapshots have no %s value", len(m.report.History)-len(points), currency))
	}
	if len(points) == 1 {
		return append(lines, "  Refresh again to add a second point")
	}

	low, high := points[0].value, points[0].value
	for _, p := range points[1:] {
		low, high = decimal.Min(low, p.value), decimal.Max(high, p.value)
	}
	maximum, minimum := high.StringFixed(2), low.StringFixed(2)
	labelWidth := max(len(maximum), len(minimum))
	width := min(m.width, 104) - labelWidth - 5
	if width < 18 {
		return lines
	}
	rows := min(10, max(3, m.pageSize()-len(lines)-2))
	grid := make([][]rune, rows)
	for i := range grid {
		grid[i] = []rune(strings.Repeat(" ", width))
	}
	start, end := m.report.History[0].At, m.report.History[len(m.report.History)-1].At
	elapsed := end.Sub(start).Milliseconds()
	span := high.Sub(low)
	for _, p := range points {
		x, y := width-1, rows/2
		if elapsed > 0 {
			x = int(p.at.Sub(start).Milliseconds() * int64(width-1) / elapsed)
		}
		if !span.IsZero() {
			y = int(high.Sub(p.value).Mul(decimal.NewFromInt(int64(rows-1))).DivRound(span, 0).IntPart())
		}
		grid[y][x] = '●'
	}
	for i, row := range grid {
		label := ""
		switch {
		case span.IsZero() && i == rows/2:
			label = maximum
		case !span.IsZero() && i == 0:
			label = maximum
		case !span.IsZero() && i == rows-1:
			label = minimum
		}
		lines = append(lines, fmt.Sprintf("  %*s │%s", labelWidth, label, strings.TrimRight(string(row), " ")))
	}
	indent := strings.Repeat(" ", labelWidth+3)
	lines = append(lines, indent+"└"+strings.Repeat("─", width))
	axisFormat := "02 Jan 06"
	if start.Local().Format("2006-01-02") == end.Local().Format("2006-01-02") {
		axisFormat = "15:04:05"
	}
	left, right := start.Local().Format(axisFormat), end.Local().Format(axisFormat)
	return append(lines, indent+" "+left+strings.Repeat(" ", width-len(left)-len(right))+right)
}
