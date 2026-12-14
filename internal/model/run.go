package model

import "time"

// RunStatus represents the lifecycle state of a run or step.
type RunStatus string

const (
	RunStatusPending  RunStatus = "pending"
	RunStatusRunning  RunStatus = "running"
	RunStatusSuccess  RunStatus = "success"
	RunStatusFailed   RunStatus = "failed"
	RunStatusCanceled RunStatus = "canceled"
)

// IsTerminal reports whether the status is a completed state.
func (s RunStatus) IsTerminal() bool {
	return s == RunStatusSuccess || s == RunStatusFailed || s == RunStatusCanceled
}

// TriggerSource records whether a run was initiated via CLI or Web UI.
type TriggerSource string

const (
	TriggerCLI TriggerSource = "cli"
	TriggerWeb TriggerSource = "web"
)

// Run represents a single execution instance of a Command.
type Run struct {
	ID          string         `json:"id"`
	CommandID   string         `json:"command_id"`
	CommandName string         `json:"command_name"`
	Trigger     TriggerSource  `json:"trigger"`
	Params      map[string]any `json:"params,omitempty"`
	Status      RunStatus      `json:"status"`
	ExitCode    int            `json:"exit_code"`
	Error       string         `json:"error,omitempty"`
	StartedAt   time.Time      `json:"started_at"`
	FinishedAt  *time.Time     `json:"finished_at,omitempty"`
	DurationMs  int64          `json:"duration_ms"`
	Steps       []RunStep      `json:"steps,omitempty"`
}

// RunStep tracks the execution status of an individual step within a Run.
type RunStep struct {
	ID          int64      `json:"id,omitempty"`
	RunID       string     `json:"run_id"`
	StepIndex   int        `json:"step_index"`
	StepID      string     `json:"step_id"`
	StepName    string     `json:"step_name"`
	RenderedCmd string     `json:"rendered_cmd"`
	Status      RunStatus  `json:"status"`
	ExitCode    int        `json:"exit_code"`
	Error       string     `json:"error,omitempty"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
	DurationMs  int64      `json:"duration_ms"`
}

// LogStream identifies the source stream of a log line.
type LogStream string

const (
	LogStreamStdout LogStream = "stdout"
	LogStreamStderr LogStream = "stderr"
	LogStreamSystem LogStream = "system"
)

// LogEntry represents a single line of output from a run.
type LogEntry struct {
	ID        int64     `json:"id,omitempty"`
	RunID     string    `json:"run_id"`
	StepIndex int       `json:"step_index"`
	Stream    LogStream `json:"stream"`
	Content   string    `json:"content"`
	Timestamp time.Time `json:"timestamp"`
}

// RunEvent is broadcast over the live event hub (CLI & SSE).
type RunEvent struct {
	Type string    `json:"type"` // "run_started", "step_started", "log", "step_finished", "run_finished"
	Run  *Run      `json:"run,omitempty"`
	Step *RunStep  `json:"step,omitempty"`
	Log  *LogEntry `json:"log,omitempty"`
}

// DryRunStep represents a rendered step preview without executing it.
type DryRunStep struct {
	StepIndex int               `json:"step_index"`
	StepID    string            `json:"step_id"`
	StepName  string            `json:"step_name"`
	Type      RunnerType        `json:"type"`
	Shell     string            `json:"shell"`
	Workdir   string            `json:"workdir"`
	Env       map[string]string `json:"env,omitempty"`
	Command   string            `json:"command"`
}

// DryRunResult is returned when executing with --dry-run.
type DryRunResult struct {
	CommandID   string         `json:"command_id"`
	CommandName string         `json:"command_name"`
	Params      map[string]any `json:"params"`
	Steps       []DryRunStep   `json:"steps"`
}
