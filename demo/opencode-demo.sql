PRAGMA foreign_keys = ON;

DROP TABLE IF EXISTS part;
DROP TABLE IF EXISTS message;
DROP TABLE IF EXISTS session;
DROP TABLE IF EXISTS project;

CREATE TABLE project (
  id TEXT PRIMARY KEY,
  worktree TEXT,
  name TEXT
);

CREATE TABLE session (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  title TEXT NOT NULL,
  time_created INTEGER NOT NULL,
  time_updated INTEGER NOT NULL,
  time_archived INTEGER,
  summary_additions INTEGER,
  summary_deletions INTEGER,
  summary_files INTEGER,
  FOREIGN KEY (project_id) REFERENCES project(id) ON DELETE CASCADE
);

CREATE TABLE message (
  id TEXT PRIMARY KEY,
  session_id TEXT NOT NULL,
  time_created INTEGER NOT NULL,
  time_updated INTEGER NOT NULL,
  data TEXT NOT NULL,
  FOREIGN KEY (session_id) REFERENCES session(id) ON DELETE CASCADE
);

CREATE TABLE part (
  id TEXT PRIMARY KEY,
  message_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  time_created INTEGER NOT NULL,
  time_updated INTEGER NOT NULL,
  data TEXT NOT NULL,
  FOREIGN KEY (message_id) REFERENCES message(id) ON DELETE CASCADE,
  FOREIGN KEY (session_id) REFERENCES session(id) ON DELETE CASCADE
);

INSERT INTO project (id, worktree, name) VALUES
  ('p-manager', '/Users/demo/dev/opencode-manager', 'opencode-manager'),
  ('p-agent', '/Users/demo/dev/agent-workbench', 'agent-workbench'),
  ('p-platform', '/Users/demo/dev/platform-api', 'platform-api');

CREATE TEMP TABLE demo_session_seed (
  id TEXT PRIMARY KEY,
  project_id TEXT NOT NULL,
  title TEXT NOT NULL,
  days_ago INTEGER NOT NULL,
  archived_days_ago INTEGER,
  provider TEXT NOT NULL,
  model TEXT NOT NULL,
  agent TEXT NOT NULL,
  cost REAL NOT NULL,
  tokens_in INTEGER NOT NULL,
  tokens_out INTEGER NOT NULL,
  tokens_reasoning INTEGER NOT NULL,
  cache_read INTEGER NOT NULL,
  cache_write INTEGER NOT NULL,
  storage_kb INTEGER NOT NULL,
  additions INTEGER NOT NULL,
  deletions INTEGER NOT NULL,
  files INTEGER NOT NULL
);

INSERT INTO demo_session_seed VALUES
  ('s-visual-readme', 'p-manager', 'Design visual README with VHS', 1, NULL, 'anthropic', 'claude-sonnet-4.5', 'general', 36.40, 188000, 32000, 14000, 61000, 12000, 1180, 1240, 340, 14),
  ('s-charm-v2', 'p-manager', 'Migrate TUI to Charm v2 components', 2, NULL, 'openai', 'gpt-5.5', 'general', 44.80, 226000, 41000, 27000, 88000, 18000, 1540, 980, 420, 18),
  ('s-storage-scan', 'p-manager', 'Profile SQLite analytics queries', 4, NULL, 'anthropic', 'claude-opus-4.1', 'explore', 21.15, 142000, 18000, 7000, 45000, 7000, 860, 320, 120, 6),
  ('s-cleanup-flow', 'p-agent', 'Harden cleanup and vacuum workflow', 8, NULL, 'openai', 'gpt-5.5', 'general', 28.70, 164000, 26000, 9000, 52000, 9000, 980, 760, 210, 11),
  ('s-tooling', 'p-manager', 'Prepare linting and project hygiene', 16, NULL, 'anthropic', 'claude-sonnet-4.5', 'general', 12.25, 71000, 15000, 3000, 21000, 4000, 520, 280, 80, 5),
  ('s-release-debug', 'p-platform', 'Debug release automation checks', 42, NULL, 'openai', 'gpt-5.1', 'general', 9.90, 66000, 12000, 2000, 18000, 3000, 420, 140, 60, 4),
  ('s-agent-experiment', 'p-agent', 'Archive stale multi-agent experiment', 128, 1, 'anthropic', 'claude-haiku-4.5', 'explore', 5.35, 38000, 7000, 1000, 9000, 1200, 760, 90, 20, 2),
  ('s-auth-refactor', 'p-platform', 'Refactor auth service review thread', 190, NULL, 'openai', 'gpt-5.1', 'general', 17.65, 93000, 17000, 4000, 24000, 4200, 640, 420, 130, 8);

INSERT INTO session (
  id,
  project_id,
  title,
  time_created,
  time_updated,
  time_archived,
  summary_additions,
  summary_deletions,
  summary_files
)
SELECT
  id,
  project_id,
  title,
  CAST(strftime('%s', 'now', '-' || days_ago || ' days') AS INTEGER) * 1000,
  CAST(strftime('%s', 'now', '-' || max(days_ago - 1, 0) || ' days') AS INTEGER) * 1000,
  CASE
    WHEN archived_days_ago IS NULL THEN NULL
    ELSE CAST(strftime('%s', 'now', '-' || archived_days_ago || ' days') AS INTEGER) * 1000
  END,
  additions,
  deletions,
  files
FROM demo_session_seed;

INSERT INTO message (id, session_id, time_created, time_updated, data)
SELECT
  'msg-user-' || id,
  id,
  CAST(strftime('%s', 'now', '-' || days_ago || ' days') AS INTEGER) * 1000,
  CAST(strftime('%s', 'now', '-' || days_ago || ' days') AS INTEGER) * 1000,
  json_object('role', 'user', 'agent', agent, 'model', json_object('providerID', provider, 'modelID', model))
FROM demo_session_seed;

INSERT INTO message (id, session_id, time_created, time_updated, data)
SELECT
  'msg-assistant-' || id,
  id,
  CAST(strftime('%s', 'now', '-' || days_ago || ' days', '+5 minutes') AS INTEGER) * 1000,
  CAST(strftime('%s', 'now', '-' || days_ago || ' days', '+8 minutes') AS INTEGER) * 1000,
  json_object('role', 'assistant', 'agent', agent, 'model', json_object('providerID', provider, 'modelID', model))
FROM demo_session_seed;

INSERT INTO part (id, message_id, session_id, time_created, time_updated, data)
SELECT
  'step-finish-' || id,
  'msg-assistant-' || id,
  id,
  CAST(strftime('%s', 'now', '-' || days_ago || ' days', '+8 minutes') AS INTEGER) * 1000,
  CAST(strftime('%s', 'now', '-' || days_ago || ' days', '+8 minutes') AS INTEGER) * 1000,
  json_object(
    'type', 'step-finish',
    'reason', 'end_turn',
    'cost', cost,
    'tokens', json_object(
      'input', tokens_in,
      'output', tokens_out,
      'reasoning', tokens_reasoning,
      'total', tokens_in + tokens_out + tokens_reasoning,
      'cache', json_object('read', cache_read, 'write', cache_write)
    )
  )
FROM demo_session_seed;

CREATE TEMP TABLE demo_tool_seed (
  session_id TEXT NOT NULL,
  suffix TEXT NOT NULL,
  tool TEXT NOT NULL,
  minute_offset INTEGER NOT NULL,
  payload_kb INTEGER NOT NULL
);

INSERT INTO demo_tool_seed VALUES
  ('s-visual-readme', 'read-1', 'read', 2, 260),
  ('s-visual-readme', 'edit-1', 'edit', 4, 360),
  ('s-visual-readme', 'bash-1', 'bash', 7, 220),
  ('s-charm-v2', 'grep-1', 'grep', 2, 180),
  ('s-charm-v2', 'edit-1', 'edit', 5, 430),
  ('s-charm-v2', 'bash-1', 'bash', 9, 280),
  ('s-storage-scan', 'read-1', 'read', 3, 240),
  ('s-storage-scan', 'bash-1', 'bash', 6, 290),
  ('s-cleanup-flow', 'read-1', 'read', 2, 210),
  ('s-cleanup-flow', 'edit-1', 'edit', 5, 340),
  ('s-cleanup-flow', 'bash-1', 'bash', 8, 250),
  ('s-tooling', 'edit-1', 'edit', 4, 220),
  ('s-release-debug', 'bash-1', 'bash', 3, 180),
  ('s-agent-experiment', 'task-1', 'task', 3, 420),
  ('s-auth-refactor', 'read-1', 'read', 2, 260),
  ('s-auth-refactor', 'grep-1', 'grep', 6, 220);

INSERT INTO part (id, message_id, session_id, time_created, time_updated, data)
SELECT
  'tool-' || t.session_id || '-' || t.suffix,
  'msg-assistant-' || t.session_id,
  t.session_id,
  CAST(strftime('%s', 'now', '-' || s.days_ago || ' days', '+' || t.minute_offset || ' minutes') AS INTEGER) * 1000,
  CAST(strftime('%s', 'now', '-' || s.days_ago || ' days', '+' || t.minute_offset || ' minutes') AS INTEGER) * 1000,
  json_object(
    'type', 'tool',
    'tool', t.tool,
    'path', CASE t.tool WHEN 'bash' THEN 'make test' WHEN 'task' THEN 'parallel agents' ELSE 'src/ui.go' END,
    'result', replace(hex(zeroblob(t.payload_kb * 1024)), '00', 'x')
  )
FROM demo_tool_seed t
JOIN demo_session_seed s ON s.id = t.session_id;

DROP TABLE demo_tool_seed;
DROP TABLE demo_session_seed;
