package engine

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dop-engine/dop/internal/config"
	"github.com/dop-engine/dop/internal/model"
	"github.com/dop-engine/dop/internal/store"
)

func newTestEngine(t *testing.T) (*Engine, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "dop.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return New(st, dir), st
}

func TestEngineSequentialAndSecretMasking(t *testing.T) {
	eng, st := newTestEngine(t)

	cmd := &model.Command{
		ID:          "multi-step",
		Name:        "Multi Step Test",
		Description: "Tests sequential steps, defaults, and secret masking",
		Params: []model.Param{
			{Name: "greeting", Type: model.ParamTypeString, Default: "Hello"},
			{Name: "count", Type: model.ParamTypeNumber, Default: 2},
			{Name: "api_key", Type: model.ParamTypeSecret, Required: true},
		},
		Steps: []model.Step{
			{ID: "s1", Name: "Echo greeting", Run: `echo "{{ .Params.greeting }} x{{ .Params.count }}"`},
			{ID: "s2", Name: "Leak secret", Run: `echo "using token={{ .Params.api_key }}"`},
		},
	}
	if err := config.NormalizeAndValidate(cmd); err != nil {
		t.Fatalf("validate: %v", err)
	}

	run, err := eng.RunSync(context.Background(), cmd, map[string]any{
		"api_key": "super-secret-value-999",
	}, model.TriggerCLI, nil)
	if err != nil {
		t.Fatalf("RunSync: %v", err)
	}
	if run.Status != model.RunStatusSuccess || run.ExitCode != 0 {
		t.Fatalf("expected success, got status=%s exit=%d err=%s", run.Status, run.ExitCode, run.Error)
	}

	// Verify persisted run redacted secret parameter.
	persisted, err := st.GetRun(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	if persisted.Params["api_key"] != "***" {
		t.Fatalf("expected api_key param redacted, got %v", persisted.Params["api_key"])
	}
	if len(persisted.Steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(persisted.Steps))
	}
	if strings.Contains(persisted.Steps[1].RenderedCmd, "super-secret-value-999") {
		t.Fatalf("rendered cmd leaked secret: %s", persisted.Steps[1].RenderedCmd)
	}

	logs, err := st.GetLogs(context.Background(), run.ID, 0)
	if err != nil {
		t.Fatalf("GetLogs: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("expected 2 log lines, got %d", len(logs))
	}
	if logs[0].Content != "Hello x2" {
		t.Fatalf("unexpected step 1 output: %q", logs[0].Content)
	}
	if logs[1].Content != "using token=***" {
		t.Fatalf("expected masked secret in logs, got %q", logs[1].Content)
	}
}

func TestEngineStepFailureHaltsPipeline(t *testing.T) {
	eng, st := newTestEngine(t)

	cmd := &model.Command{
		ID:          "fail-stop",
		Name:        "Fail Stop",
		Description: "Fails on step 1 and skips step 2",
		Steps: []model.Step{
			{Name: "Fail", Run: "echo boom >&2; exit 42"},
			{Name: "Should not run", Run: "echo should-never-appear"},
		},
	}
	_ = config.NormalizeAndValidate(cmd)

	run, err := eng.RunSync(context.Background(), cmd, nil, model.TriggerCLI, nil)
	if err != nil {
		t.Fatalf("RunSync returned error: %v", err)
	}
	if run.Status != model.RunStatusFailed || run.ExitCode != 42 {
		t.Fatalf("expected failed exit=42, got status=%s exit=%d", run.Status, run.ExitCode)
	}

	persisted, err := st.GetRun(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("GetRun: %v", err)
	}
	if persisted.Steps[0].Status != model.RunStatusFailed || persisted.Steps[1].Status != model.RunStatusPending {
		t.Fatalf("unexpected step statuses: %+v", persisted.Steps)
	}
}

func TestEngineCancelRunningProcess(t *testing.T) {
	eng, st := newTestEngine(t)

	cmd := &model.Command{
		ID:          "slow-cmd",
		Name:        "Slow Command",
		Description: "Sleeps so we can cancel it",
		Steps: []model.Step{
			{Name: "Sleep", Run: "echo started; sleep 10; echo finished"},
		},
	}
	_ = config.NormalizeAndValidate(cmd)

	run, err := eng.StartAsync(cmd, nil, model.TriggerWeb)
	if err != nil {
		t.Fatalf("StartAsync: %v", err)
	}

	time.Sleep(150 * time.Millisecond)
	if err := eng.CancelRun(run.ID); err != nil {
		t.Fatalf("CancelRun: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r, err := st.GetRun(context.Background(), run.ID)
		if err == nil && r.Status.IsTerminal() {
			if r.Status != model.RunStatusCanceled {
				t.Fatalf("expected canceled status, got %s", r.Status)
			}
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out waiting for canceled run to finish")
}
