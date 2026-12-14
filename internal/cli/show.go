package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newShowCmd(app *App) *cobra.Command {
	var jsonOutput bool

	cmd := &cobra.Command{
		Use:     "show <command-id>",
		Aliases: []string{"info", "get"},
		Short:   "Inspect detailed information, parameters, and steps of a shortcut command",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			_, repo, err := app.openWorkspace()
			if err != nil {
				return err
			}
			command, err := repo.Get(args[0])
			if err != nil {
				return err
			}

			if jsonOutput {
				return writeJSON(app.Out, command)
			}

			fmt.Fprintf(app.Out, "ID:          %s\n", command.ID)
			fmt.Fprintf(app.Out, "Name:        %s\n", command.Name)
			fmt.Fprintf(app.Out, "Group:       %s\n", command.EffectiveGroup())
			if len(command.Tags) > 0 {
				fmt.Fprintf(app.Out, "Tags:        %s\n", strings.Join(command.Tags, ", "))
			}
			if command.Workdir != "" {
				fmt.Fprintf(app.Out, "Workdir:     %s\n", command.Workdir)
			}
			if command.Timeout != "" {
				fmt.Fprintf(app.Out, "Timeout:     %s\n", command.Timeout)
			}
			if command.Confirm {
				fmt.Fprintf(app.Out, "Confirm:     yes (requires confirmation in Web UI)\n")
			}
			fmt.Fprintf(app.Out, "Source:      %s\n", command.SourcePath)
			fmt.Fprintf(app.Out, "\nDescription:\n  %s\n", command.Description)
			if command.Usage != "" {
				fmt.Fprintf(app.Out, "\nUsage:\n  %s\n", command.Usage)
			}

			if len(command.Params) > 0 {
				fmt.Fprintln(app.Out, "\nParameters:")
				tw := tabwriter.NewWriter(app.Out, 0, 4, 2, ' ', 0)
				fmt.Fprintln(tw, "  NAME\tTYPE\tREQUIRED\tDEFAULT\tDESCRIPTION")
				for _, p := range command.Params {
					def := "-"
					if p.Default != nil {
						if p.Type == "secret" {
							def = "***"
						} else {
							def = fmt.Sprint(p.Default)
						}
					}
					req := "no"
					if p.Required {
						req = "yes"
					}
					desc := p.Description
					if len(p.Options) > 0 {
						desc = strings.TrimSpace(desc + fmt.Sprintf(" [options: %s]", strings.Join(p.Options, "|")))
					}
					fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s\n", p.Name, p.Type, req, def, desc)
				}
				_ = tw.Flush()
			}

			fmt.Fprintln(app.Out, "\nSteps:")
			for i, s := range command.Steps {
				fmt.Fprintf(app.Out, "  %d. %s (%s)\n", i+1, s.Name, s.Type)
				for _, line := range strings.Split(s.Run, "\n") {
					fmt.Fprintf(app.Out, "     $ %s\n", line)
				}
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output as JSON")
	return cmd
}
