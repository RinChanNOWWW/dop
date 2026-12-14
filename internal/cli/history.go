package cli

import (
	"context"
	"fmt"
	"text/tabwriter"

	"github.com/dop-engine/dop/internal/model"
	"github.com/dop-engine/dop/internal/store"
	"github.com/spf13/cobra"
)

func newHistoryCmd(app *App) *cobra.Command {
	var (
		commandID  string
		status     string
		limit      int
		jsonOutput bool
	)

	cmd := &cobra.Command{
		Use:     "history",
		Aliases: []string{"runs"},
		Short:   "View shortcut command execution history",
		RunE: func(c *cobra.Command, args []string) error {
			deps, err := app.openRuntime()
			if err != nil {
				return err
			}
			defer deps.Close()

			runs, err := deps.store.ListRuns(context.Background(), store.ListRunsFilter{
				CommandID: commandID,
				Status:    model.RunStatus(status),
				Limit:     limit,
			})
			if err != nil {
				return err
			}

			if jsonOutput {
				if runs == nil {
					runs = []*model.Run{}
				}
				return writeJSON(app.Out, runs)
			}

			if len(runs) == 0 {
				fmt.Fprintln(app.Out, "No execution history yet.")
				return nil
			}

			tw := tabwriter.NewWriter(app.Out, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "RUN ID\tCOMMAND\tTRIGGER\tSTATUS\tDURATION\tSTARTED")
			for _, r := range runs {
				fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%dms\t%s\n",
					r.ID,
					r.CommandID,
					r.Trigger,
					r.Status,
					r.DurationMs,
					r.StartedAt.Local().Format("2006-01-02 15:04:05"),
				)
			}
			return tw.Flush()
		},
	}

	cmd.Flags().StringVarP(&commandID, "command", "c", "", "Filter history by command ID")
	cmd.Flags().StringVarP(&status, "status", "s", "", "Filter history by status (running|success|failed|canceled)")
	cmd.Flags().IntVarP(&limit, "limit", "n", 20, "Maximum number of records to display")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output as JSON")

	return cmd
}

func newLogsCmd(app *App) *cobra.Command {
	var jsonOutput bool

	cmd := &cobra.Command{
		Use:   "logs <run-id>",
		Short: "View detailed logs and step results for a specific execution run",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			deps, err := app.openRuntime()
			if err != nil {
				return err
			}
			defer deps.Close()

			run, err := deps.store.GetRun(context.Background(), args[0])
			if err != nil {
				return err
			}
			logs, err := deps.store.GetLogs(context.Background(), run.ID, 0)
			if err != nil {
				return err
			}

			if jsonOutput {
				if logs == nil {
					logs = []model.LogEntry{}
				}
				return writeJSON(app.Out, map[string]any{
					"run":  run,
					"logs": logs,
				})
			}

			fmt.Fprintf(app.Out, "Run:      %s\n", run.ID)
			fmt.Fprintf(app.Out, "Command:  %s (%s)\n", run.CommandName, run.CommandID)
			fmt.Fprintf(app.Out, "Trigger:  %s\n", run.Trigger)
			fmt.Fprintf(app.Out, "Status:   %s (exit=%d, %dms)\n", run.Status, run.ExitCode, run.DurationMs)
			fmt.Fprintf(app.Out, "Started:  %s\n", run.StartedAt.Local().Format("2006-01-02 15:04:05"))
			if run.Error != "" {
				fmt.Fprintf(app.Out, "Error:    %s\n", run.Error)
			}

			if len(logs) > 0 {
				fmt.Fprintln(app.Out, "\n--- Logs ---")
				for _, l := range logs {
					fmt.Fprintf(app.Out, "[%s][step %d][%s] %s\n",
						l.Timestamp.Local().Format("15:04:05"),
						l.StepIndex+1,
						l.Stream,
						l.Content,
					)
				}
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output as JSON")
	return cmd
}
