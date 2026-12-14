package cli

import (
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/dop-engine/dop/internal/model"
	"github.com/spf13/cobra"
)

func newListCmd(app *App) *cobra.Command {
	var (
		groupFilter string
		tagFilter   string
		jsonOutput  bool
	)

	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List registered shortcut commands",
		RunE: func(c *cobra.Command, args []string) error {
			_, repo, err := app.openWorkspace()
			if err != nil {
				return err
			}
			commands, err := repo.List()
			if err != nil {
				return err
			}

			filtered := make([]*model.Command, 0, len(commands))
			for _, item := range commands {
				if groupFilter != "" && !strings.EqualFold(item.EffectiveGroup(), groupFilter) {
					continue
				}
				if tagFilter != "" && !slices.ContainsFunc(item.Tags, func(t string) bool {
					return strings.EqualFold(t, tagFilter)
				}) {
					continue
				}
				filtered = append(filtered, item)
			}

			if jsonOutput {
				return writeJSON(app.Out, filtered)
			}

			if len(filtered) == 0 {
				fmt.Fprintln(app.Out, "No shortcut commands found. Use 'dop add --json ...' or create YAML files in your dop commands directory.")
				return nil
			}

			tw := tabwriter.NewWriter(app.Out, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tw, "ID\tGROUP\tNAME\tPARAMS\tSTEPS\tDESCRIPTION")
			for _, item := range filtered {
				desc := truncateOneLine(item.Description, 60)
				fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\t%s\n",
					item.ID,
					item.EffectiveGroup(),
					item.Name,
					len(item.Params),
					len(item.Steps),
					desc,
				)
			}
			return tw.Flush()
		},
	}

	cmd.Flags().StringVarP(&groupFilter, "group", "g", "", "Filter commands by group")
	cmd.Flags().StringVarP(&tagFilter, "tag", "t", "", "Filter commands by tag")
	cmd.Flags().BoolVar(&jsonOutput, "json", false, "Output as JSON")

	return cmd
}

func truncateOneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}
