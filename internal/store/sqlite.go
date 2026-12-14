package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dop-engine/dop/internal/model"
	_ "modernc.org/sqlite"
)

var ErrRunNotFound = errors.New("run not found")

// ListRunsFilter controls querying run history.
type ListRunsFilter struct {
	CommandID string
	Status    model.RunStatus
	Limit     int
	Offset    int
}

// Store persists runs, step states, and log lines in SQLite.
type Store struct {
	db *sql.DB
}

// Open opens (and migrates) the SQLite database at dbPath with WAL mode enabled.
func Open(dbPath string) (*Store, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	// SQLite handles concurrent writers best across processes via WAL while keeping
	// single-writer serialization inside each process to avoid SQLITE_BUSY errors.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS runs (
	id TEXT PRIMARY KEY,
	command_id TEXT NOT NULL,
	command_name TEXT NOT NULL,
	trigger_source TEXT NOT NULL,
	params_json TEXT NOT NULL DEFAULT '{}',
	status TEXT NOT NULL,
	exit_code INTEGER NOT NULL DEFAULT 0,
	error TEXT NOT NULL DEFAULT '',
	started_at TEXT NOT NULL,
	finished_at TEXT,
	duration_ms INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_runs_started_at ON runs(started_at DESC);
CREATE INDEX IF NOT EXISTS idx_runs_command_started ON runs(command_id, started_at DESC);

CREATE TABLE IF NOT EXISTS run_steps (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
	step_index INTEGER NOT NULL,
	step_id TEXT NOT NULL,
	step_name TEXT NOT NULL,
	rendered_cmd TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL,
	exit_code INTEGER NOT NULL DEFAULT 0,
	error TEXT NOT NULL DEFAULT '',
	started_at TEXT,
	finished_at TEXT,
	duration_ms INTEGER NOT NULL DEFAULT 0,
	UNIQUE(run_id, step_index)
);

CREATE INDEX IF NOT EXISTS idx_run_steps_run ON run_steps(run_id, step_index);

CREATE TABLE IF NOT EXISTS run_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	run_id TEXT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
	step_index INTEGER NOT NULL,
	stream TEXT NOT NULL,
	content TEXT NOT NULL,
	timestamp TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_run_logs_run ON run_logs(run_id, id);

CREATE TABLE IF NOT EXISTS command_orders (
	command_id TEXT PRIMARY KEY,
	position INTEGER NOT NULL
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return fmt.Errorf("migrate sqlite schema: %w", err)
	}
	return nil
}

// CreateRun inserts a new Run and its initial steps inside a transaction.
func (s *Store) CreateRun(ctx context.Context, run *model.Run) error {
	paramsJSON := "{}"
	if len(run.Params) > 0 {
		raw, err := json.Marshal(run.Params)
		if err != nil {
			return fmt.Errorf("marshal run params: %w", err)
		}
		paramsJSON = string(raw)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO runs (id, command_id, command_name, trigger_source, params_json, status, exit_code, error, started_at, finished_at, duration_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		run.ID,
		run.CommandID,
		run.CommandName,
		string(run.Trigger),
		paramsJSON,
		string(run.Status),
		run.ExitCode,
		run.Error,
		formatTime(run.StartedAt),
		formatNullableTime(run.FinishedAt),
		run.DurationMs,
	)
	if err != nil {
		return fmt.Errorf("insert run: %w", err)
	}

	for i := range run.Steps {
		st := &run.Steps[i]
		res, err := tx.ExecContext(ctx, `
			INSERT INTO run_steps (run_id, step_index, step_id, step_name, rendered_cmd, status, exit_code, error, started_at, finished_at, duration_ms)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			run.ID,
			st.StepIndex,
			st.StepID,
			st.StepName,
			st.RenderedCmd,
			string(st.Status),
			st.ExitCode,
			st.Error,
			formatNullableTime(st.StartedAt),
			formatNullableTime(st.FinishedAt),
			st.DurationMs,
		)
		if err != nil {
			return fmt.Errorf("insert run_step %d: %w", st.StepIndex, err)
		}
		if id, err := res.LastInsertId(); err == nil {
			st.ID = id
		}
	}

	return tx.Commit()
}

// UpdateRun updates status, exit code, error, and timing for a Run.
func (s *Store) UpdateRun(ctx context.Context, run *model.Run) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE runs
		SET status = ?, exit_code = ?, error = ?, finished_at = ?, duration_ms = ?
		WHERE id = ?
	`,
		string(run.Status),
		run.ExitCode,
		run.Error,
		formatNullableTime(run.FinishedAt),
		run.DurationMs,
		run.ID,
	)
	if err != nil {
		return fmt.Errorf("update run %s: %w", run.ID, err)
	}
	return nil
}

// UpdateRunStep updates an individual step's rendered command, status, exit code, and timing.
func (s *Store) UpdateRunStep(ctx context.Context, step *model.RunStep) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE run_steps
		SET rendered_cmd = ?, status = ?, exit_code = ?, error = ?, started_at = ?, finished_at = ?, duration_ms = ?
		WHERE run_id = ? AND step_index = ?
	`,
		step.RenderedCmd,
		string(step.Status),
		step.ExitCode,
		step.Error,
		formatNullableTime(step.StartedAt),
		formatNullableTime(step.FinishedAt),
		step.DurationMs,
		step.RunID,
		step.StepIndex,
	)
	if err != nil {
		return fmt.Errorf("update run_step %s[%d]: %w", step.RunID, step.StepIndex, err)
	}
	return nil
}

// AppendLog writes a single log entry to SQLite and populates entry.ID.
func (s *Store) AppendLog(ctx context.Context, entry *model.LogEntry) error {
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO run_logs (run_id, step_index, stream, content, timestamp)
		VALUES (?, ?, ?, ?, ?)
	`,
		entry.RunID,
		entry.StepIndex,
		string(entry.Stream),
		entry.Content,
		formatTime(entry.Timestamp),
	)
	if err != nil {
		return fmt.Errorf("insert run_log: %w", err)
	}
	if id, err := res.LastInsertId(); err == nil {
		entry.ID = id
	}
	return nil
}

// GetRun returns a Run with its Steps populated.
func (s *Store) GetRun(ctx context.Context, runID string) (*model.Run, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, command_id, command_name, trigger_source, params_json, status, exit_code, error, started_at, finished_at, duration_ms
		FROM runs
		WHERE id = ?
	`, runID)

	run, err := scanRun(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", ErrRunNotFound, runID)
		}
		return nil, err
	}

	steps, err := s.getRunSteps(ctx, runID)
	if err != nil {
		return nil, err
	}
	run.Steps = steps
	return run, nil
}

// ListRuns returns historical runs ordered newest-first.
func (s *Store) ListRuns(ctx context.Context, filter ListRunsFilter) ([]*model.Run, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	if filter.Limit > 500 {
		filter.Limit = 500
	}

	var conds []string
	var args []any

	if filter.CommandID != "" {
		conds = append(conds, "command_id = ?")
		args = append(args, filter.CommandID)
	}
	if filter.Status != "" {
		conds = append(conds, "status = ?")
		args = append(args, string(filter.Status))
	}

	query := `SELECT id, command_id, command_name, trigger_source, params_json, status, exit_code, error, started_at, finished_at, duration_ms FROM runs`
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY started_at DESC LIMIT ? OFFSET ?"
	args = append(args, filter.Limit, filter.Offset)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer rows.Close()

	var runs []*model.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return runs, nil
}

// LatestRunsByCommand returns a map of command_id -> most recent Run.
func (s *Store) LatestRunsByCommand(ctx context.Context) (map[string]*model.Run, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.id, r.command_id, r.command_name, r.trigger_source, r.params_json, r.status, r.exit_code, r.error, r.started_at, r.finished_at, r.duration_ms
		FROM runs r
		INNER JOIN (
			SELECT command_id, MAX(started_at) AS max_started
			FROM runs
			GROUP BY command_id
		) latest ON r.command_id = latest.command_id AND r.started_at = latest.max_started
	`)
	if err != nil {
		return nil, fmt.Errorf("query latest runs by command: %w", err)
	}
	defer rows.Close()

	out := make(map[string]*model.Run)
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out[r.CommandID] = r
	}
	return out, rows.Err()
}

// GetLogs returns all log entries for runID with id > afterID.
func (s *Store) GetLogs(ctx context.Context, runID string, afterID int64) ([]model.LogEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, run_id, step_index, stream, content, timestamp
		FROM run_logs
		WHERE run_id = ? AND id > ?
		ORDER BY id ASC
	`, runID, afterID)
	if err != nil {
		return nil, fmt.Errorf("query logs for %s: %w", runID, err)
	}
	defer rows.Close()

	var logs []model.LogEntry
	for rows.Next() {
		var entry model.LogEntry
		var stream, ts string
		if err := rows.Scan(&entry.ID, &entry.RunID, &entry.StepIndex, &stream, &entry.Content, &ts); err != nil {
			return nil, err
		}
		entry.Stream = model.LogStream(stream)
		entry.Timestamp = parseTime(ts)
		logs = append(logs, entry)
	}
	return logs, rows.Err()
}

// GetCommandOrders returns the saved display positions (command_id -> position) for dashboard cards.
func (s *Store) GetCommandOrders(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT command_id, position FROM command_orders`)
	if err != nil {
		return nil, fmt.Errorf("query command_orders: %w", err)
	}
	defer rows.Close()

	orders := make(map[string]int)
	for rows.Next() {
		var id string
		var pos int
		if err := rows.Scan(&id, &pos); err != nil {
			return nil, err
		}
		orders[id] = pos
	}
	return orders, rows.Err()
}

// SaveCommandOrders persists the full ordered list of command IDs atomically.
func (s *Store) SaveCommandOrders(ctx context.Context, ids []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `DELETE FROM command_orders`); err != nil {
		return fmt.Errorf("clear command_orders: %w", err)
	}

	stmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO command_orders (command_id, position) VALUES (?, ?)`)
	if err != nil {
		return fmt.Errorf("prepare insert command_orders: %w", err)
	}
	defer stmt.Close()

	for i, id := range ids {
		if id == "" {
			continue
		}
		if _, err := stmt.ExecContext(ctx, id, i); err != nil {
			return fmt.Errorf("insert command order %s: %w", id, err)
		}
	}
	return tx.Commit()
}

func (s *Store) getRunSteps(ctx context.Context, runID string) ([]model.RunStep, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, run_id, step_index, step_id, step_name, rendered_cmd, status, exit_code, error, started_at, finished_at, duration_ms
		FROM run_steps
		WHERE run_id = ?
		ORDER BY step_index ASC
	`, runID)
	if err != nil {
		return nil, fmt.Errorf("query run_steps for %s: %w", runID, err)
	}
	defer rows.Close()

	var steps []model.RunStep
	for rows.Next() {
		var st model.RunStep
		var status string
		var startedAt, finishedAt sql.NullString
		if err := rows.Scan(
			&st.ID,
			&st.RunID,
			&st.StepIndex,
			&st.StepID,
			&st.StepName,
			&st.RenderedCmd,
			&status,
			&st.ExitCode,
			&st.Error,
			&startedAt,
			&finishedAt,
			&st.DurationMs,
		); err != nil {
			return nil, err
		}
		st.Status = model.RunStatus(status)
		st.StartedAt = parseNullableTime(startedAt)
		st.FinishedAt = parseNullableTime(finishedAt)
		steps = append(steps, st)
	}
	return steps, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRun(scanner rowScanner) (*model.Run, error) {
	var r model.Run
	var trigger, paramsJSON, status, startedAt string
	var finishedAt sql.NullString
	if err := scanner.Scan(
		&r.ID,
		&r.CommandID,
		&r.CommandName,
		&trigger,
		&paramsJSON,
		&status,
		&r.ExitCode,
		&r.Error,
		&startedAt,
		&finishedAt,
		&r.DurationMs,
	); err != nil {
		return nil, err
	}
	r.Trigger = model.TriggerSource(trigger)
	r.Status = model.RunStatus(status)
	r.StartedAt = parseTime(startedAt)
	r.FinishedAt = parseNullableTime(finishedAt)
	if paramsJSON != "" && paramsJSON != "{}" {
		var m map[string]any
		if err := json.Unmarshal([]byte(paramsJSON), &m); err == nil {
			r.Params = m
		}
	}
	return &r, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func formatNullableTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t, _ = time.Parse(time.RFC3339, s)
	}
	return t
}

func parseNullableTime(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	t := parseTime(ns.String)
	return &t
}
