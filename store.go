package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

const defaultTimeout = 5 * time.Minute

type Session struct {
	ID               string
	ProjectID        string
	Title            string
	ProjectPath      string
	ProjectName      string
	ProjectLabel     string
	Created          time.Time
	Updated          time.Time
	Archived         bool
	SummaryAdditions int64
	SummaryDeletions int64
	SummaryFiles     int64
}

type Message struct {
	ID        string
	SessionID string
	Created   time.Time
	Role      string
	Provider  string
	Model     string
	Agent     string
}

type StepFinish struct {
	ID              string
	MessageID       string
	SessionID       string
	Created         time.Time
	Cost            float64
	TokensIn        float64
	TokensOut       float64
	TokensReasoning float64
	TokensTotal     float64
	CacheRead       float64
	CacheWrite      float64
	FinishReason    string
}

type Storage struct {
	SessionID string
	DataBytes int64
	PartCount int64
}

type ToolUsage struct {
	SessionID string
	Created   time.Time
	ToolName  string
}

type Dataset struct {
	DBPath      string
	DBSizeBytes int64
	LoadedAt    time.Time
	Location    *time.Location
	MinDate     time.Time
	MaxDate     time.Time
	Vacuum      VacuumStats

	Sessions []Session
	Messages []Message
	Steps    []StepFinish
	Storage  map[string]Storage
	Tools    []ToolUsage
}

func defaultDBPath() string {
	if path := os.Getenv("OPENCODE_DB"); strings.TrimSpace(path) != "" {
		return path
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "opencode.db"
	}

	return filepath.Join(home, ".local", "share", "opencode", "opencode.db")
}

func LoadDataset(dbPath string) (Dataset, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	info, err := os.Stat(dbPath)
	if err != nil {
		return Dataset{}, fmt.Errorf("stat database: %w", err)
	}
	if info.IsDir() {
		return Dataset{}, fmt.Errorf("database path is a directory: %s", dbPath)
	}

	location, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		location = time.Local
	}

	db, err := openSQLite(dbPath, true)
	if err != nil {
		return Dataset{}, err
	}
	defer db.Close()

	sessions, err := loadSessions(ctx, db, location)
	if err != nil {
		return Dataset{}, err
	}

	messages, err := loadMessages(ctx, db, location)
	if err != nil {
		return Dataset{}, err
	}

	steps, err := loadStepFinishes(ctx, db, location)
	if err != nil {
		return Dataset{}, err
	}

	storage, err := loadStorage(ctx, db)
	if err != nil {
		return Dataset{}, err
	}

	tools, err := loadToolUsage(ctx, db, location)
	if err != nil {
		return Dataset{}, err
	}

	vacuum, err := loadVacuumStats(ctx, db, dbPath)
	if err != nil {
		return Dataset{}, err
	}

	minDate, maxDate := sessionDateBounds(sessions, location)

	return Dataset{
		DBPath:      dbPath,
		DBSizeBytes: info.Size(),
		LoadedAt:    time.Now().In(location),
		Location:    location,
		MinDate:     minDate,
		MaxDate:     maxDate,
		Vacuum:      vacuum,
		Sessions:    sessions,
		Messages:    messages,
		Steps:       steps,
		Storage:     storage,
		Tools:       tools,
	}, nil
}

func openSQLite(dbPath string, readOnly bool) (*sql.DB, error) {
	dsn := dbPath
	if readOnly {
		dsn = sqliteFileURI(dbPath, map[string]string{"mode": "ro"})
	}

	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA temp_store=MEMORY;",
	}
	if !readOnly {
		pragmas = append(pragmas, "PRAGMA journal_mode=WAL;")
	}

	for _, pragma := range pragmas {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("set sqlite pragma %q: %w", pragma, err)
		}
	}

	return db, nil
}

func sqliteFileURI(dbPath string, params map[string]string) string {
	if absolutePath, err := filepath.Abs(dbPath); err == nil {
		dbPath = absolutePath
	}

	uri := url.URL{Scheme: "file", Path: dbPath}
	query := uri.Query()
	for key, value := range params {
		query.Set(key, value)
	}
	uri.RawQuery = query.Encode()
	return uri.String()
}

func loadSessions(ctx context.Context, db *sql.DB, location *time.Location) ([]Session, error) {
	rows, err := db.QueryContext(ctx, `
        SELECT
            s.id,
            s.project_id,
            s.title,
            s.time_created,
            s.time_updated,
            s.time_archived,
            s.summary_additions,
            s.summary_deletions,
            s.summary_files,
            p.worktree,
            p.name
        FROM session s
        LEFT JOIN project p ON p.id = s.project_id
    `)
	if err != nil {
		return nil, fmt.Errorf("query sessions: %w", err)
	}
	defer rows.Close()

	var sessions []Session
	for rows.Next() {
		var session Session
		var archivedAt sql.NullInt64
		var additions, deletions, files sql.NullInt64
		var projectPath, projectName sql.NullString
		var createdAt, updatedAt int64

		if err := rows.Scan(
			&session.ID,
			&session.ProjectID,
			&session.Title,
			&createdAt,
			&updatedAt,
			&archivedAt,
			&additions,
			&deletions,
			&files,
			&projectPath,
			&projectName,
		); err != nil {
			return nil, fmt.Errorf("scan session: %w", err)
		}

		session.Created = unixMillis(createdAt, location)
		session.Updated = unixMillis(updatedAt, location)
		session.Archived = archivedAt.Valid && archivedAt.Int64 > 0
		session.SummaryAdditions = nullInt(additions)
		session.SummaryDeletions = nullInt(deletions)
		session.SummaryFiles = nullInt(files)
		session.ProjectPath = nullString(projectPath)
		session.ProjectName = nullString(projectName)
		session.ProjectLabel = projectLabel(session.ProjectName, session.ProjectPath)

		sessions = append(sessions, session)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sessions: %w", err)
	}

	return sessions, nil
}

func loadMessages(ctx context.Context, db *sql.DB, location *time.Location) ([]Message, error) {
	rows, err := db.QueryContext(ctx, `
        SELECT
            m.id,
            m.session_id,
            m.time_created,
            json_extract(m.data, '$.role'),
            json_extract(m.data, '$.model.providerID'),
            json_extract(m.data, '$.model.modelID'),
            json_extract(m.data, '$.agent')
        FROM message m
    `)
	if err != nil {
		return nil, fmt.Errorf("query messages: %w", err)
	}
	defer rows.Close()

	var messages []Message
	for rows.Next() {
		var message Message
		var createdAt int64
		var role, provider, modelName, agent sql.NullString

		if err := rows.Scan(
			&message.ID,
			&message.SessionID,
			&createdAt,
			&role,
			&provider,
			&modelName,
			&agent,
		); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}

		message.Created = unixMillis(createdAt, location)
		message.Role = nullString(role)
		message.Provider = nullString(provider)
		message.Model = nullString(modelName)
		message.Agent = nullString(agent)
		messages = append(messages, message)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate messages: %w", err)
	}

	return messages, nil
}

func loadStepFinishes(ctx context.Context, db *sql.DB, location *time.Location) ([]StepFinish, error) {
	rows, err := db.QueryContext(ctx, `
        SELECT
            p.id,
            p.message_id,
            p.session_id,
            p.time_created,
            json_extract(p.data, '$.cost'),
            json_extract(p.data, '$.tokens.input'),
            json_extract(p.data, '$.tokens.output'),
            json_extract(p.data, '$.tokens.reasoning'),
            json_extract(p.data, '$.tokens.total'),
            json_extract(p.data, '$.tokens.cache.read'),
            json_extract(p.data, '$.tokens.cache.write'),
            json_extract(p.data, '$.reason')
        FROM part p
        WHERE json_extract(p.data, '$.type') = 'step-finish'
    `)
	if err != nil {
		return nil, fmt.Errorf("query step finishes: %w", err)
	}
	defer rows.Close()

	var steps []StepFinish
	for rows.Next() {
		var step StepFinish
		var createdAt int64
		var cost, tokensIn, tokensOut, tokensReasoning, tokensTotal, cacheRead, cacheWrite sql.NullFloat64
		var finishReason sql.NullString

		if err := rows.Scan(
			&step.ID,
			&step.MessageID,
			&step.SessionID,
			&createdAt,
			&cost,
			&tokensIn,
			&tokensOut,
			&tokensReasoning,
			&tokensTotal,
			&cacheRead,
			&cacheWrite,
			&finishReason,
		); err != nil {
			return nil, fmt.Errorf("scan step finish: %w", err)
		}

		step.Created = unixMillis(createdAt, location)
		step.Cost = nullFloat(cost)
		step.TokensIn = nullFloat(tokensIn)
		step.TokensOut = nullFloat(tokensOut)
		step.TokensReasoning = nullFloat(tokensReasoning)
		step.TokensTotal = normalizedTokenTotal(step.TokensIn, step.TokensOut, step.TokensReasoning, nullFloat(tokensTotal))
		step.CacheRead = nullFloat(cacheRead)
		step.CacheWrite = nullFloat(cacheWrite)
		step.FinishReason = nullString(finishReason)
		steps = append(steps, step)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate step finishes: %w", err)
	}

	return steps, nil
}

func loadStorage(ctx context.Context, db *sql.DB) (map[string]Storage, error) {
	rows, err := db.QueryContext(ctx, `
        SELECT
            p.session_id,
            SUM(LENGTH(p.data)),
            COUNT(*)
        FROM part p
        GROUP BY p.session_id
    `)
	if err != nil {
		return nil, fmt.Errorf("query storage: %w", err)
	}
	defer rows.Close()

	storage := make(map[string]Storage)
	for rows.Next() {
		var item Storage
		if err := rows.Scan(&item.SessionID, &item.DataBytes, &item.PartCount); err != nil {
			return nil, fmt.Errorf("scan storage: %w", err)
		}
		storage[item.SessionID] = item
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate storage: %w", err)
	}

	return storage, nil
}

func loadToolUsage(ctx context.Context, db *sql.DB, location *time.Location) ([]ToolUsage, error) {
	rows, err := db.QueryContext(ctx, `
        SELECT
            p.session_id,
            p.time_created,
            json_extract(p.data, '$.tool')
        FROM part p
        WHERE json_extract(p.data, '$.type') = 'tool'
    `)
	if err != nil {
		return nil, fmt.Errorf("query tool usage: %w", err)
	}
	defer rows.Close()

	var tools []ToolUsage
	for rows.Next() {
		var tool ToolUsage
		var createdAt int64
		var toolName sql.NullString
		if err := rows.Scan(&tool.SessionID, &createdAt, &toolName); err != nil {
			return nil, fmt.Errorf("scan tool usage: %w", err)
		}

		tool.Created = unixMillis(createdAt, location)
		tool.ToolName = nullString(toolName)
		if tool.ToolName == "" {
			tool.ToolName = "unknown"
		}
		tools = append(tools, tool)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tool usage: %w", err)
	}

	return tools, nil
}

func loadVacuumStats(ctx context.Context, db *sql.DB, dbPath string) (VacuumStats, error) {
	var freelistCount, pageSize, pageCount, autoVacuum int64
	for query, target := range map[string]*int64{
		"PRAGMA freelist_count;": &freelistCount,
		"PRAGMA page_size;":      &pageSize,
		"PRAGMA page_count;":     &pageCount,
		"PRAGMA auto_vacuum;":    &autoVacuum,
	} {
		if err := db.QueryRowContext(ctx, query).Scan(target); err != nil {
			return VacuumStats{}, fmt.Errorf("query %s: %w", strings.TrimSuffix(query, ";"), err)
		}
	}

	info, err := os.Stat(dbPath)
	if err != nil {
		return VacuumStats{}, fmt.Errorf("stat database for vacuum: %w", err)
	}

	freeDisk, err := freeDiskBytes(filepath.Dir(dbPath))
	if err != nil {
		return VacuumStats{}, err
	}

	deadBytes := freelistCount * pageSize
	liveBytes := (pageCount - freelistCount) * pageSize
	canDirect := freeDisk > liveBytes+(50*1024*1024)

	return VacuumStats{
		DBSizeBytes:   info.Size(),
		PageSize:      pageSize,
		PageCount:     pageCount,
		FreelistCount: freelistCount,
		LiveBytes:     liveBytes,
		DeadBytes:     deadBytes,
		FreeDiskBytes: freeDisk,
		AutoVacuum:    autoVacuum,
		CanDirect:     canDirect,
	}, nil
}

func LoadVacuumStats(dbPath string) (VacuumStats, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultTimeout)
	defer cancel()

	db, err := openSQLite(dbPath, true)
	if err != nil {
		return VacuumStats{}, err
	}
	defer db.Close()

	return loadVacuumStats(ctx, db, dbPath)
}

func freeDiskBytes(path string) (int64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, fmt.Errorf("stat filesystem: %w", err)
	}

	return int64(stat.Bavail) * int64(stat.Bsize), nil
}

func sessionDateBounds(sessions []Session, location *time.Location) (time.Time, time.Time) {
	if len(sessions) == 0 {
		today := dayStart(time.Now().In(location))
		return today, today
	}

	minDate := dayStart(sessions[0].Created)
	maxDate := minDate
	for _, session := range sessions[1:] {
		created := dayStart(session.Created)
		if created.Before(minDate) {
			minDate = created
		}
		if created.After(maxDate) {
			maxDate = created
		}
	}

	return minDate, maxDate
}

func unixMillis(ms int64, location *time.Location) time.Time {
	return time.UnixMilli(ms).In(location)
}

func dayStart(t time.Time) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, t.Location())
}

func dayEnd(t time.Time) time.Time {
	return dayStart(t).Add(24*time.Hour - time.Nanosecond)
}

func normalizedTokenTotal(input, output, reasoning, total float64) float64 {
	calculated := input + output + reasoning
	if calculated > 0 {
		return calculated
	}
	return total
}

func projectLabel(name, path string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	if strings.TrimSpace(path) != "" {
		return filepath.Base(path)
	}
	return "unknown"
}

func nullString(value sql.NullString) string {
	if !value.Valid {
		return ""
	}
	return value.String
}

func nullInt(value sql.NullInt64) int64 {
	if !value.Valid {
		return 0
	}
	return value.Int64
}

func nullFloat(value sql.NullFloat64) float64 {
	if !value.Valid {
		return 0
	}
	return value.Float64
}
