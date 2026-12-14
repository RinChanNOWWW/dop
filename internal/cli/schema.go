package cli

import (
	"github.com/dop-engine/dop/internal/model"
	"github.com/spf13/cobra"
)

func newSchemaCmd(app *App) *cobra.Command {
	return &cobra.Command{
		Use:   "schema",
		Short: "Print the JSON Schema for defining shortcut commands",
		RunE: func(c *cobra.Command, args []string) error {
			return writeJSON(app.Out, model.CommandJSONSchema())
		},
	}
}
