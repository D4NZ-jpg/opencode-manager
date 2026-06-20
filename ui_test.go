package main

import (
	"strings"
	"testing"
	"time"
)

func TestLoadingViewAnimatesActivity(t *testing.T) {
	m := newModel("/tmp/opencode.db")
	before := m.View()

	updated, cmd := m.Update(activityTickMsg(time.Now()))
	if cmd == nil {
		t.Fatal("expected loading activity to schedule another tick")
	}

	after := updated.(model).View()
	if before == after {
		t.Fatal("expected loading view to change after activity tick")
	}
	if !strings.Contains(after, "Elapsed:") {
		t.Fatal("expected loading view to show elapsed time")
	}
}
