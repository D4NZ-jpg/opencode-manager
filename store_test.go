package main

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadDatasetReadsOpenCodeSchema(t *testing.T) {
	t.Parallel()

	dbPath := filepath.Join(t.TempDir(), "opencode.db")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}

	statements := []string{
		`CREATE TABLE project (id TEXT PRIMARY KEY, worktree TEXT NOT NULL, name TEXT, vcs TEXT, icon_url TEXT, icon_color TEXT, time_created INTEGER, time_updated INTEGER, time_initialized INTEGER, sandboxes TEXT, commands TEXT, icon_url_override TEXT);`,
		`CREATE TABLE session (id TEXT PRIMARY KEY, project_id TEXT NOT NULL, parent_id TEXT, slug TEXT, directory TEXT, title TEXT NOT NULL, version TEXT, share_url TEXT, summary_additions INTEGER, summary_deletions INTEGER, summary_files INTEGER, summary_diffs TEXT, revert TEXT, permission TEXT, time_created INTEGER NOT NULL, time_updated INTEGER NOT NULL, time_compacting INTEGER, time_archived INTEGER, workspace_id TEXT, path TEXT, agent TEXT, model TEXT, cost REAL NOT NULL DEFAULT 0, tokens_input INTEGER NOT NULL DEFAULT 0, tokens_output INTEGER NOT NULL DEFAULT 0, tokens_reasoning INTEGER NOT NULL DEFAULT 0, tokens_cache_read INTEGER NOT NULL DEFAULT 0, tokens_cache_write INTEGER NOT NULL DEFAULT 0, metadata TEXT, FOREIGN KEY(project_id) REFERENCES project(id) ON DELETE CASCADE);`,
		`CREATE TABLE message (id TEXT PRIMARY KEY, session_id TEXT NOT NULL, time_created INTEGER NOT NULL, time_updated INTEGER NOT NULL, data TEXT NOT NULL, FOREIGN KEY(session_id) REFERENCES session(id) ON DELETE CASCADE);`,
		`CREATE TABLE part (id TEXT PRIMARY KEY, message_id TEXT NOT NULL, session_id TEXT NOT NULL, time_created INTEGER NOT NULL, time_updated INTEGER NOT NULL, data TEXT NOT NULL, FOREIGN KEY(message_id) REFERENCES message(id) ON DELETE CASCADE);`,
		`INSERT INTO project (id, worktree, name, sandboxes) VALUES ('p1', '/tmp/example', 'Example', '[]');`,
		`INSERT INTO session (id, project_id, slug, directory, title, version, time_created, time_updated) VALUES ('s1', 'p1', 'slug', '/tmp/example', 'Test Session', '1', 1700000000000, 1700000001000);`,
		`INSERT INTO message (id, session_id, time_created, time_updated, data) VALUES ('m1', 's1', 1700000000000, 1700000000000, '{"role":"assistant","model":{"providerID":"anthropic","modelID":"claude"},"agent":"build"}');`,
		`INSERT INTO part (id, message_id, session_id, time_created, time_updated, data) VALUES ('part1', 'm1', 's1', 1700000000000, 1700000000000, '{"type":"step-finish","cost":0.5,"tokens":{"input":10,"output":20,"reasoning":5,"cache":{"read":7,"write":3}},"reason":"stop"}');`,
		`INSERT INTO part (id, message_id, session_id, time_created, time_updated, data) VALUES ('part2', 'm1', 's1', 1700000000000, 1700000000000, '{"type":"tool","tool":"bash"}');`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("exec %q: %v", statement, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite: %v", err)
	}

	dataset, err := LoadDataset(dbPath)
	if err != nil {
		t.Fatalf("load dataset: %v", err)
	}

	if got := len(dataset.Sessions); got != 1 {
		t.Fatalf("sessions = %d, want 1", got)
	}
	if got := dataset.Sessions[0].ProjectLabel; got != "Example" {
		t.Fatalf("project label = %q, want Example", got)
	}
	if got := len(dataset.Messages); got != 1 {
		t.Fatalf("messages = %d, want 1", got)
	}
	if got := dataset.Messages[0].Model; got != "claude" {
		t.Fatalf("model = %q, want claude", got)
	}
	if got := len(dataset.Steps); got != 1 {
		t.Fatalf("steps = %d, want 1", got)
	}
	if got := dataset.Steps[0].TokensTotal; got != 35 {
		t.Fatalf("tokens total = %v, want 35", got)
	}
	if got := len(dataset.Tools); got != 1 {
		t.Fatalf("tools = %d, want 1", got)
	}
	if got := dataset.Tools[0].ToolName; got != "bash" {
		t.Fatalf("tool = %q, want bash", got)
	}
	if got := dataset.Storage["s1"].PartCount; got != 2 {
		t.Fatalf("part count = %d, want 2", got)
	}
}

func TestNormalizedTokenTotalFallsBackToTotal(t *testing.T) {
	t.Parallel()

	if got := normalizedTokenTotal(0, 0, 0, 42); got != 42 {
		t.Fatalf("fallback total = %v, want 42", got)
	}
	if got := normalizedTokenTotal(1, 2, 3, 42); got != 6 {
		t.Fatalf("calculated total = %v, want 6", got)
	}
}

func TestSQLiteFileURIUsesAbsolutePathForRelativePaths(t *testing.T) {
	t.Parallel()

	uri := sqliteFileURI(filepath.Join("demo", "opencode.db"), map[string]string{"mode": "ro"})
	if !strings.HasPrefix(uri, "file:///") {
		t.Fatalf("sqlite URI = %q, want absolute file URI", uri)
	}
	if strings.Contains(uri, "file://demo") {
		t.Fatalf("sqlite URI = %q, should not treat relative path segment as authority", uri)
	}
}

func TestProjectLabelFallbacksToWorktreeBase(t *testing.T) {
	t.Parallel()

	if got := projectLabel("", "/Users/dan/project"); got != "project" {
		t.Fatalf("project label = %q, want project", got)
	}
	if got := projectLabel("", ""); got != "unknown" {
		t.Fatalf("empty project label = %q, want unknown", got)
	}
}

func TestAgeDaysDoesNotGoNegative(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 19, 12, 0, 0, 0, time.UTC)
	created := now.Add(24 * time.Hour)
	if got := ageDays(created, now); got != 0 {
		t.Fatalf("age days = %d, want 0", got)
	}
}
