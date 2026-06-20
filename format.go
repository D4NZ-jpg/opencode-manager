package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

type barRow struct {
	Label  string
	Value  float64
	Suffix string
}

type countRow struct {
	Label string
	Count int
}

var sparklineRunes = []rune("▁▂▃▄▅▆▇█")

func formatInt(value int64) string {
	negative := value < 0
	if negative {
		value = -value
	}

	digits := strconv.FormatInt(value, 10)
	groups := make([]string, 0, len(digits)/3+1)
	for len(digits) > 3 {
		groups = append(groups, digits[len(digits)-3:])
		digits = digits[:len(digits)-3]
	}
	groups = append(groups, digits)

	for left, right := 0, len(groups)-1; left < right; left, right = left+1, right-1 {
		groups[left], groups[right] = groups[right], groups[left]
	}

	formatted := strings.Join(groups, ",")
	if negative {
		return "-" + formatted
	}
	return formatted
}

func formatMoney(value float64) string {
	return "$" + formatDecimal(value, 2)
}

func formatDecimal(value float64, precision int) string {
	text := fmt.Sprintf("%.*f", precision, value)
	parts := strings.SplitN(text, ".", 2)
	integer, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return text
	}

	if len(parts) == 1 {
		return formatInt(integer)
	}
	return formatInt(integer) + "." + parts[1]
}

func formatTokens(value float64) string {
	switch {
	case value >= 1_000_000_000:
		return formatDecimal(value/1_000_000_000, 1) + "B"
	case value >= 1_000_000:
		return formatDecimal(value/1_000_000, 1) + "M"
	case value >= 1_000:
		return formatDecimal(value/1_000, 1) + "K"
	default:
		return formatInt(int64(value))
	}
}

func formatBytesSI(bytes int64) string {
	value := float64(bytes)
	switch {
	case bytes >= 1_000_000_000:
		return formatDecimal(value/1_000_000_000, 2) + " GB"
	case bytes >= 1_000_000:
		return formatDecimal(value/1_000_000, 1) + " MB"
	case bytes >= 1_000:
		return formatDecimal(value/1_000, 1) + " KB"
	default:
		return formatInt(bytes) + " B"
	}
}

func formatDate(t time.Time) string {
	return t.Format("2006-01-02")
}

func formatDateTime(t time.Time) string {
	return t.Format("2006-01-02 15:04")
}

func truncate(value string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width == 1 {
		return string(runes[:1])
	}
	return string(runes[:width-1]) + "~"
}

func padRight(value string, width int) string {
	value = truncate(value, width)
	padding := width - len([]rune(value))
	if padding <= 0 {
		return value
	}
	return value + strings.Repeat(" ", padding)
}

func renderTable(headers []string, rows [][]string, widths []int, cursor int, selected map[int]bool) string {
	var builder strings.Builder

	builder.WriteString("  ")
	for index, header := range headers {
		if index > 0 {
			builder.WriteString("  ")
		}
		builder.WriteString(padRight(header, widths[index]))
	}
	builder.WriteByte('\n')

	builder.WriteString("  ")
	for index, width := range widths {
		if index > 0 {
			builder.WriteString("  ")
		}
		builder.WriteString(strings.Repeat("─", width))
	}
	builder.WriteByte('\n')

	for rowIndex, row := range rows {
		marker := "  "
		if rowIndex == cursor {
			marker = "▶ "
		}
		if selected[rowIndex] {
			marker = "✓ "
			if rowIndex == cursor {
				marker = "● "
			}
		}

		builder.WriteString(marker)
		for columnIndex, cell := range row {
			if columnIndex > 0 {
				builder.WriteString("  ")
			}
			builder.WriteString(padRight(cell, widths[columnIndex]))
		}
		builder.WriteByte('\n')
	}

	return strings.TrimRight(builder.String(), "\n")
}

func renderBars(rows []barRow, width int) string {
	if len(rows) == 0 {
		return "  no data"
	}

	maxValue := 0.0
	maxLabel := 0
	for _, row := range rows {
		maxValue = math.Max(maxValue, row.Value)
		if length := len([]rune(row.Label)); length > maxLabel {
			maxLabel = length
		}
	}
	if maxValue <= 0 {
		maxValue = 1
	}

	barWidth := width - maxLabel - 18
	if barWidth < 8 {
		barWidth = 8
	}

	var builder strings.Builder
	for _, row := range rows {
		filled := int(math.Round(row.Value / maxValue * float64(barWidth)))
		if row.Value > 0 && filled == 0 {
			filled = 1
		}
		if filled > barWidth {
			filled = barWidth
		}

		builder.WriteString("  ")
		builder.WriteString(padRight(row.Label, maxLabel))
		builder.WriteString("  ")
		builder.WriteString(strings.Repeat("█", filled))
		builder.WriteString(strings.Repeat("░", barWidth-filled))
		builder.WriteString("  ")
		builder.WriteString(row.Suffix)
		builder.WriteByte('\n')
	}

	return strings.TrimRight(builder.String(), "\n")
}

func renderSparkline(rows []barRow, width int) string {
	if len(rows) == 0 {
		return "no data"
	}
	if width <= 0 {
		width = len(rows)
	}
	if len(rows) > width {
		rows = rows[len(rows)-width:]
	}

	minValue := rows[0].Value
	maxValue := rows[0].Value
	for _, row := range rows[1:] {
		minValue = math.Min(minValue, row.Value)
		maxValue = math.Max(maxValue, row.Value)
	}
	if maxValue <= 0 {
		return strings.Repeat(string(sparklineRunes[0]), len(rows))
	}

	span := maxValue - minValue
	var builder strings.Builder
	for _, row := range rows {
		level := len(sparklineRunes) - 1
		if span > 0 {
			level = int(math.Round((row.Value - minValue) / span * float64(len(sparklineRunes)-1)))
		}
		if level < 0 {
			level = 0
		}
		if level >= len(sparklineRunes) {
			level = len(sparklineRunes) - 1
		}
		builder.WriteRune(sparklineRunes[level])
	}
	return builder.String()
}

func renderGauge(label string, value, maxValue float64, width int) string {
	if maxValue <= 0 {
		maxValue = 1
	}

	percent := value / maxValue
	if percent < 0 {
		percent = 0
	}
	if percent > 1 {
		percent = 1
	}

	labelWidth := minInt(maxInt(len([]rune(label)), 10), 18)
	barWidth := width - labelWidth - 12
	if barWidth < 8 {
		barWidth = 8
	}

	filled := int(math.Round(percent * float64(barWidth)))
	if value > 0 && filled == 0 {
		filled = 1
	}
	if filled > barWidth {
		filled = barWidth
	}

	return fmt.Sprintf("  %s  %s%s  %5.1f%%", padRight(label, labelWidth), strings.Repeat("█", filled), strings.Repeat("░", barWidth-filled), percent*100)
}

func topCounts(counts map[string]int, limit int) []countRow {
	rows := make([]countRow, 0, len(counts))
	for label, count := range counts {
		if strings.TrimSpace(label) == "" {
			label = "unknown"
		}
		rows = append(rows, countRow{Label: label, Count: count})
	}

	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count == rows[j].Count {
			return rows[i].Label < rows[j].Label
		}
		return rows[i].Count > rows[j].Count
	})

	if len(rows) > limit {
		rows = rows[:limit]
	}

	return rows
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func minInt(left, right int) int {
	if left < right {
		return left
	}
	return right
}
