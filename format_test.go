package main

import (
	"strings"
	"testing"
)

func TestRenderBarsUsesBlockTrack(t *testing.T) {
	view := renderBars([]barRow{
		{Label: "low", Value: 1, Suffix: "1"},
		{Label: "high", Value: 4, Suffix: "4"},
	}, 40)

	if !strings.Contains(view, "█") {
		t.Fatal("expected filled block glyph in bar chart")
	}
	if !strings.Contains(view, "░") {
		t.Fatal("expected empty track glyph in bar chart")
	}
}

func TestRenderSparklineShowsTrend(t *testing.T) {
	view := renderSparkline([]barRow{
		{Label: "a", Value: 1},
		{Label: "b", Value: 2},
		{Label: "c", Value: 8},
	}, 10)

	if view == "no data" {
		t.Fatal("expected sparkline for populated rows")
	}
	if !strings.ContainsRune(view, '█') {
		t.Fatalf("expected sparkline to include a peak glyph, got %q", view)
	}
}

func TestRenderGaugeClampsPercent(t *testing.T) {
	view := renderGauge("dead", 150, 100, 32)

	if !strings.Contains(view, "100.0%") {
		t.Fatalf("expected gauge to clamp at 100%%, got %q", view)
	}
}
