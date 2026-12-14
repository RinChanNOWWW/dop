package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/dop-engine/dop/internal/model"
	"github.com/spf13/cobra"
)

func newRunCmd(app *App) *cobra.Command {
	var (
		paramsJSON string
		paramsFile string
		paramPairs []string
		dryRun     bool
		jsonOutput bool
	)

	cmd := &cobra.Command{
		Use:   "run <command-id>",
		Short: "Execute a registered shortcut command",
		Long: `Execute a registered shortcut command sequentially and record its execution history and logs in SQLite.

Parameters can be passed as a JSON object via --params (or --params-file) and/or individual -p key=value overrides.
Omitted parameters automatically fall back to their configured default values.`,
		Example: `  # Run with default parameters
  dop run hello-dop

  # Pass parameters via JSON
  dop run hello-dop --params '{"target":"Alice","detail":false}'

  # Override individual parameters
  dop run hello-dop -p target=Bob -p detail=true

  # Preview rendered commands without executing
  dop run hello-dop --params '{"target":"Alice"}' --dry-run`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			rawParams, err := parseRunParams(paramsJSON, paramsFile, paramPairs, c.InOrStdin())
			if err != nil {
				return err
			}

			deps, err := app.openRuntime()
			if err != nil {
				return err
			}
			defer deps.Close()

			command, err := deps.repo.Get(args[0])
			if err != nil {
				return err
			}

			if dryRun {
				res, err := deps.engine.DryRun(command, rawParams)
				if err != nil {
					return err
				}
				if jsonOutput {
					return writeJSON(app.Out, res)
				}
				fmt.Fprintf(app.Out, "Dry-run: %s (%s)\n", res.CommandName, res.CommandID)
				if len(res.Params) > 0 {
					pb, _ := json.Marshal(res.Params)
					fmt.Fprintf(app.Out, "Params:  %s\n", string(pb))
				}
				for _, s := range res.Steps {
					fmt.Fprintf(app.Out, "\n[%d/%d] %s (%s)\n", s.StepIndex+1, len(res.Steps), s.StepName, s.Shell)
					if s.Workdir != "" {
						fmt.Fprintf(app.Out, "  workdir: %s\n", s.Workdir)
					}
					for _, line := range strings.Split(s.Command, "\n") {
						fmt.Fprintf(app.Out, "  $ %s\n", line)
					}
				}
				return nil
			}

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			var collectedLogs []model.LogEntry
			onEvent := func(ev model.RunEvent) {
				if jsonOutput {
					if ev.Type == "log" && ev.Log != nil {
						collectedLogs = append(collectedLogs, *ev.Log)
					}
					return
				}
				switch ev.Type {
				case "step_started":
					if ev.Step != nil {
						fmt.Fprintf(app.ErrOut, "==> [%d/%d] %s\n", ev.Step.StepIndex+1, len(command.Steps), ev.Step.StepName)
					}
				case "log":
					if ev.Log != nil {
						if ev.Log.Stream == model.LogStreamStderr || ev.Log.Stream == model.LogStreamSystem {
							fmt.Fprintln(app.ErrOut, ev.Log.Content)
						} else {
							fmt.Fprintln(app.Out, ev.Log.Content)
						}
					}
				case "step_finished":
					if ev.Step != nil && ev.Step.Status != model.RunStatusSuccess {
						fmt.Fprintf(app.ErrOut, "xxx step %q %s (exit=%d, %dms)\n", ev.Step.StepName, ev.Step.Status, ev.Step.ExitCode, ev.Step.DurationMs)
					}
				}
			}

			run, err := deps.engine.RunSync(ctx, command, rawParams, model.TriggerCLI, onEvent)
			if err != nil {
				return err
			}

			if jsonOutput {
				if err := writeJSON(app.Out, map[string]any{
					"run":  run,
					"logs": collectedLogs,
				}); err != nil {
					return err
				}
			} else {
				fmt.Fprintf(app.ErrOut, "Run %s finished: %s (%dms)\n", run.ID, run.Status, run.DurationMs)
			}

			if run.Status != model.RunStatusSuccess {
				code := run.ExitCode
				if code <= 0 {
					code = 1
				}
				return &ExitCodeError{Code: code}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&paramsJSON, "params", "", "Parameters as a JSON object (or '-' to read JSON from stdin)")
	cmd.Flags().StringVar(&paramsFile, "params-file", "", "Path to a JSON file containing run parameters")
	cmd.Flags().StringArrayVarP(&paramPairs, "param", "p", nil, "Single parameter override in key=value format (repeatable)")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Render parameters and print commands without executing")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output structured JSON execution report")

	return cmd
}

func parseRunParams(paramsJSON, paramsFile string, pairs []string, stdin io.Reader) (map[string]any, error) {
	result := make(map[string]any)

	var raw []byte
	var err error
	switch {
	case strings.TrimSpace(paramsFile) != "":
		raw, err = os.ReadFile(paramsFile)
		if err != nil {
			return nil, fmt.Errorf("read params file: %w", err)
		}
	case paramsJSON == "-":
		raw, err = io.ReadAll(stdin)
		if err != nil {
			return nil, fmt.Errorf("read params from stdin: %w", err)
		}
	case strings.TrimSpace(paramsJSON) != "":
		raw = []byte(paramsJSON)
	}

	if len(bytes.TrimSpace(raw)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&result); err != nil {
			return nil, fmt.Errorf("parse --params JSON: %w", err)
		}
	}

	for _, pair := range pairs {
		k, v, ok := strings.Cut(pair, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("invalid -p parameter %q: expected key=value", pair)
		}
		result[strings.TrimSpace(k)] = v
	}

	return result, nil
}
