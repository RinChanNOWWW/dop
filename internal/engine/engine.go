package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/dop-engine/dop/internal/model"
	"github.com/dop-engine/dop/internal/store"
	"github.com/dop-engine/dop/internal/workspace"
	"github.com/google/uuid"
)

var (
	ErrRunNotActive = errors.New("run is not active")
)

// Engine executes shortcut commands sequentially, persists runs/logs to SQLite, and broadcasts live events.
type Engine struct {
	store         *store.Store
	workspaceHome string
	hub           *Hub
	runners       map[model.RunnerType]Runner

	mu     sync.Mutex
	active map[string]context.CancelFunc
}

// New creates an Engine wired with the default ShellRunner.
func New(st *store.Store, workspaceHome string) *Engine {
	e := &Engine{
		store:         st,
		workspaceHome: workspaceHome,
		hub:           NewHub(),
		runners:       make(map[model.RunnerType]Runner),
		active:        make(map[string]context.CancelFunc),
	}
	e.RegisterRunner(NewShellRunner())
	return e
}

// RegisterRunner registers a step runner implementation (extensibility point for future runners).
func (e *Engine) RegisterRunner(r Runner) {
	e.runners[r.Type()] = r
}

// Hub returns the live event pub/sub hub.
func (e *Engine) Hub() *Hub {
	return e.hub
}

// DryRun validates parameters and renders all steps without executing anything.
func (e *Engine) DryRun(cmd *model.Command, rawParams map[string]any) (*model.DryRunResult, error) {
	resolved, err := ResolveParams(cmd, rawParams)
	if err != nil {
		return nil, err
	}

	tmplCtx := BuildTemplateContext(resolved.Values, e.workspaceHome)
	steps := make([]model.DryRunStep, 0, len(cmd.Steps))

	for i, s := range cmd.Steps {
		rendered, err := e.renderStep(cmd, s, tmplCtx, resolved.Secrets)
		if err != nil {
			return nil, fmt.Errorf("step %d (%s): %w", i+1, s.Name, err)
		}
		// Mask secrets in dry-run preview output.
		maskedEnv := make(map[string]string, len(rendered.Env))
		for k, v := range rendered.Env {
			maskedEnv[k] = MaskSecrets(v, resolved.Secrets)
		}
		steps = append(steps, model.DryRunStep{
			StepIndex: i,
			StepID:    s.ID,
			StepName:  s.Name,
			Type:      s.Type,
			Shell:     rendered.Shell,
			Workdir:   rendered.Workdir,
			Env:       maskedEnv,
			Command:   MaskSecrets(rendered.Command, resolved.Secrets),
		})
	}

	return &model.DryRunResult{
		CommandID:   cmd.ID,
		CommandName: cmd.Name,
		Params:      resolved.Redacted,
		Steps:       steps,
	}, nil
}

// RunSync executes cmd synchronously until completion, calling onEvent for every live event.
func (e *Engine) RunSync(ctx context.Context, cmd *model.Command, rawParams map[string]any, trigger model.TriggerSource, onEvent func(model.RunEvent)) (*model.Run, error) {
	resolved, run, err := e.prepareRun(ctx, cmd, rawParams, trigger)
	if err != nil {
		return nil, err
	}

	runCtx, cancel := e.withCommandTimeout(ctx, cmd.Timeout)
	e.registerActive(run.ID, cancel)
	defer func() {
		e.unregisterActive(run.ID)
		cancel()
	}()

	e.execute(runCtx, cmd, resolved, run, onEvent)
	return run, nil
}

// StartAsync validates parameters, persists the initial Run record, and executes it in the background.
func (e *Engine) StartAsync(cmd *model.Command, rawParams map[string]any, trigger model.TriggerSource) (*model.Run, error) {
	resolved, run, err := e.prepareRun(context.Background(), cmd, rawParams, trigger)
	if err != nil {
		return nil, err
	}

	runCtx, cancel := e.withCommandTimeout(context.Background(), cmd.Timeout)
	e.registerActive(run.ID, cancel)

	// Take a snapshot copy BEFORE launching the background goroutine to avoid data races.
	snapshot := cloneRun(run)

	go func() {
		defer func() {
			e.unregisterActive(run.ID)
			cancel()
		}()
		e.execute(runCtx, cmd, resolved, run, nil)
	}()

	return snapshot, nil
}

// CancelRun cancels a currently running execution managed by this engine.
func (e *Engine) CancelRun(runID string) error {
	e.mu.Lock()
	cancel, ok := e.active[runID]
	e.mu.Unlock()
	if !ok {
		return ErrRunNotActive
	}
	cancel()
	return nil
}

// IsActive reports whether runID is currently running in this process.
func (e *Engine) IsActive(runID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, ok := e.active[runID]
	return ok
}

// ActiveRunIDs returns IDs of currently running executions in this process.
func (e *Engine) ActiveRunIDs() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	ids := make([]string, 0, len(e.active))
	for id := range e.active {
		ids = append(ids, id)
	}
	return ids
}

func (e *Engine) prepareRun(ctx context.Context, cmd *model.Command, rawParams map[string]any, trigger model.TriggerSource) (*ResolvedParams, *model.Run, error) {
	resolved, err := ResolveParams(cmd, rawParams)
	if err != nil {
		return nil, nil, err
	}

	now := time.Now().UTC()
	runID := uuid.NewString()

	steps := make([]model.RunStep, len(cmd.Steps))
	for i, s := range cmd.Steps {
		steps[i] = model.RunStep{
			RunID:     runID,
			StepIndex: i,
			StepID:    s.ID,
			StepName:  s.Name,
			Status:    model.RunStatusPending,
		}
	}

	run := &model.Run{
		ID:          runID,
		CommandID:   cmd.ID,
		CommandName: cmd.Name,
		Trigger:     trigger,
		Params:      resolved.Redacted,
		Status:      model.RunStatusRunning,
		StartedAt:   now,
		Steps:       steps,
	}

	if err := e.store.CreateRun(ctx, run); err != nil {
		return nil, nil, fmt.Errorf("persist run: %w", err)
	}
	return resolved, run, nil
}

func (e *Engine) execute(ctx context.Context, cmd *model.Command, resolved *ResolvedParams, run *model.Run, onEvent func(model.RunEvent)) {
	emitEvent := func(ev model.RunEvent) {
		e.hub.Publish(run.ID, ev)
		if onEvent != nil {
			onEvent(ev)
		}
	}

	emitEvent(model.RunEvent{Type: "run_started", Run: cloneRun(run)})

	tmplCtx := BuildTemplateContext(resolved.Values, e.workspaceHome)
	finalStatus := model.RunStatusSuccess
	finalExitCode := 0
	finalErr := ""

	for i, stepDef := range cmd.Steps {
		if ctx.Err() != nil {
			finalStatus = model.RunStatusCanceled
			finalExitCode = -1
			finalErr = cancelReason(ctx.Err())
			break
		}

		stepState := &run.Steps[i]
		stepStart := time.Now().UTC()
		stepState.StartedAt = &stepStart
		stepState.Status = model.RunStatusRunning

		req, renderErr := e.renderStep(cmd, stepDef, tmplCtx, resolved.Secrets)
		if renderErr != nil {
			stepFinish := time.Now().UTC()
			stepState.FinishedAt = &stepFinish
			stepState.DurationMs = stepFinish.Sub(stepStart).Milliseconds()
			stepState.Status = model.RunStatusFailed
			stepState.ExitCode = -1
			stepState.Error = renderErr.Error()
			_ = e.store.UpdateRunStep(context.Background(), stepState)

			e.recordLog(run.ID, i, model.LogStreamSystem, fmt.Sprintf("Failed to render step %q: %v", stepDef.Name, renderErr), emitEvent)
			emitEvent(model.RunEvent{Type: "step_finished", Step: cloneStep(stepState)})

			if !stepDef.ContinueOnError {
				finalStatus = model.RunStatusFailed
				finalExitCode = -1
				finalErr = renderErr.Error()
				break
			}
			continue
		}

		stepState.RenderedCmd = MaskSecrets(req.Command, resolved.Secrets)
		_ = e.store.UpdateRunStep(context.Background(), stepState)
		emitEvent(model.RunEvent{Type: "step_started", Step: cloneStep(stepState)})

		runner, ok := e.runners[stepDef.Type]
		if !ok {
			err := fmt.Errorf("unsupported runner type %q", stepDef.Type)
			stepFinish := time.Now().UTC()
			stepState.FinishedAt = &stepFinish
			stepState.DurationMs = stepFinish.Sub(stepStart).Milliseconds()
			stepState.Status = model.RunStatusFailed
			stepState.ExitCode = -1
			stepState.Error = err.Error()
			_ = e.store.UpdateRunStep(context.Background(), stepState)
			e.recordLog(run.ID, i, model.LogStreamSystem, err.Error(), emitEvent)
			emitEvent(model.RunEvent{Type: "step_finished", Step: cloneStep(stepState)})
			finalStatus = model.RunStatusFailed
			finalExitCode = -1
			finalErr = err.Error()
			break
		}

		stepCtx, stepCancel := e.withStepTimeout(ctx, stepDef.Timeout)
		exitCode, execErr := runner.Execute(stepCtx, req, func(stream model.LogStream, line string) {
			e.recordLog(run.ID, i, stream, line, emitEvent)
		})
		stepCancel()

		stepFinish := time.Now().UTC()
		stepState.FinishedAt = &stepFinish
		stepState.DurationMs = stepFinish.Sub(stepStart).Milliseconds()
		stepState.ExitCode = exitCode

		switch {
		case execErr == nil:
			stepState.Status = model.RunStatusSuccess
		case ctx.Err() != nil:
			stepState.Status = model.RunStatusCanceled
			stepState.Error = cancelReason(ctx.Err())
			e.recordLog(run.ID, i, model.LogStreamSystem, stepState.Error, emitEvent)
		case errors.Is(execErr, context.DeadlineExceeded):
			stepState.Status = model.RunStatusFailed
			stepState.Error = fmt.Sprintf("step timed out after %s", stepDef.Timeout)
			e.recordLog(run.ID, i, model.LogStreamSystem, stepState.Error, emitEvent)
		default:
			stepState.Status = model.RunStatusFailed
			stepState.Error = execErr.Error()
		}

		_ = e.store.UpdateRunStep(context.Background(), stepState)
		emitEvent(model.RunEvent{Type: "step_finished", Step: cloneStep(stepState)})

		if stepState.Status == model.RunStatusCanceled {
			finalStatus = model.RunStatusCanceled
			finalExitCode = -1
			finalErr = stepState.Error
			break
		}
		if stepState.Status == model.RunStatusFailed && !stepDef.ContinueOnError {
			finalStatus = model.RunStatusFailed
			finalExitCode = exitCode
			finalErr = stepState.Error
			break
		}
	}

	finishedAt := time.Now().UTC()
	run.Status = finalStatus
	run.ExitCode = finalExitCode
	run.Error = finalErr
	run.FinishedAt = &finishedAt
	run.DurationMs = finishedAt.Sub(run.StartedAt).Milliseconds()
	_ = e.store.UpdateRun(context.Background(), run)

	emitEvent(model.RunEvent{Type: "run_finished", Run: cloneRun(run)})
}

func (e *Engine) renderStep(cmd *model.Command, step model.Step, tmplCtx TemplateContext, secrets []string) (StepExecRequest, error) {
	renderedCmd, err := RenderTemplate(step.ID+".run", step.Run, tmplCtx)
	if err != nil {
		return StepExecRequest{}, err
	}

	workdirTmpl := cmd.Workdir
	if step.Workdir != "" {
		workdirTmpl = step.Workdir
	}
	workdir, err := RenderTemplate(step.ID+".workdir", workdirTmpl, tmplCtx)
	if err != nil {
		return StepExecRequest{}, err
	}
	if workdir != "" {
		workdir, err = workspace.ExpandPath(workdir)
		if err != nil {
			return StepExecRequest{}, err
		}
	}

	shell := cmd.Shell
	if step.Shell != "" {
		shell = step.Shell
	}
	if shell == "" {
		shell = DefaultShell()
	}

	mergedEnv := make(map[string]string, len(cmd.Env)+len(step.Env))
	for k, v := range cmd.Env {
		rv, err := RenderTemplate("env."+k, v, tmplCtx)
		if err != nil {
			return StepExecRequest{}, err
		}
		mergedEnv[k] = rv
	}
	for k, v := range step.Env {
		rv, err := RenderTemplate(step.ID+".env."+k, v, tmplCtx)
		if err != nil {
			return StepExecRequest{}, err
		}
		mergedEnv[k] = rv
	}

	return StepExecRequest{
		Command: renderedCmd,
		Shell:   shell,
		Workdir: workdir,
		Env:     mergedEnv,
		Secrets: secrets,
	}, nil
}

func (e *Engine) recordLog(runID string, stepIndex int, stream model.LogStream, content string, emitEvent func(model.RunEvent)) {
	entry := model.LogEntry{
		RunID:     runID,
		StepIndex: stepIndex,
		Stream:    stream,
		Content:   content,
		Timestamp: time.Now().UTC(),
	}
	_ = e.store.AppendLog(context.Background(), &entry)
	entryCopy := entry
	emitEvent(model.RunEvent{
		Type: "log",
		Log:  &entryCopy,
	})
}

func (e *Engine) withCommandTimeout(parent context.Context, timeoutStr string) (context.Context, context.CancelFunc) {
	if timeoutStr == "" {
		return context.WithCancel(parent)
	}
	d, err := time.ParseDuration(timeoutStr)
	if err != nil || d <= 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, d)
}

func (e *Engine) withStepTimeout(parent context.Context, timeoutStr string) (context.Context, context.CancelFunc) {
	if timeoutStr == "" {
		return context.WithCancel(parent)
	}
	d, err := time.ParseDuration(timeoutStr)
	if err != nil || d <= 0 {
		return context.WithCancel(parent)
	}
	return context.WithTimeout(parent, d)
}

func (e *Engine) registerActive(runID string, cancel context.CancelFunc) {
	e.mu.Lock()
	e.active[runID] = cancel
	e.mu.Unlock()
}

func (e *Engine) unregisterActive(runID string) {
	e.mu.Lock()
	delete(e.active, runID)
	e.mu.Unlock()
}

func cancelReason(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "execution timed out"
	}
	return "execution canceled"
}

func cloneRun(r *model.Run) *model.Run {
	cp := *r
	cp.Steps = append([]model.RunStep(nil), r.Steps...)
	return &cp
}

func cloneStep(s *model.RunStep) *model.RunStep {
	cp := *s
	return &cp
}
