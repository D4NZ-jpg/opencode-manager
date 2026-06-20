package main

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
)

func TestLoadingViewAnimatesActivity(t *testing.T) {
	m := newModel("/tmp/opencode.db")
	before := m.View().Content

	updated, cmd := m.Update(spinner.TickMsg{})
	if cmd == nil {
		t.Fatal("expected loading activity to schedule another tick")
	}

	after := updated.(model).View().Content
	if before == after {
		t.Fatal("expected loading view to change after activity tick")
	}
	if !strings.Contains(after, "Elapsed:") {
		t.Fatal("expected loading view to show elapsed time")
	}
}
