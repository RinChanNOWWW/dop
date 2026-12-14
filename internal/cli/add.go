package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dop-engine/dop/internal/config"
	"github.com/spf13/cobra"
)

func newAddCmd(app *App) *cobra.Command {
	var (
		jsonInput  string
		filePath   string
		overwrite  bool
		jsonOutput bool
	)

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add or update a shortcut command from a JSON definition",
		Long: `Add a new shortcut command defined as JSON and save it as a clean YAML file in the dop workspace.

Provide the JSON schema via --json, --file, or standard input (piped or --json -).
Run 'dop schema' to inspect the full command JSON Schema.`,
		Example: `  # Inline JSON
  dop add --json '{"id":"disk-check","name":"Disk Check","description":"Shows disk usage","steps":[{"name":"df","run":"df -h"}]}'

  # From stdin
  cat command.json | dop add --json -

  # Update an existing command
  dop add --file deploy.json --overwrite`,
		RunE: func(c *cobra.Command, args []string) error {
			raw, err := readJSONSource(jsonInput, filePath, c.InOrStdin())
			if err != nil {
				return err
			}

			command, err := config.ParseCommandJSON(raw)
			if err != nil {
				return err
			}

			_, repo, err := app.openWorkspace()
			if err != nil {
				return err
			}

			savedPath, err := repo.Save(command, overwrite)
			if err != nil {
				return err
			}

			if jsonOutput {
				return writeJSON(app.Out, map[string]any{
					"status":  "saved",
					"path":    savedPath,
					"command": command,
				})
			}

			fmt.Fprintf(app.Out, "Saved command %q (%s) -> %s\n", command.ID, command.Name, savedPath)
			return nil
		},
	}

	cmd.Flags().StringVar(&jsonInput, "json", "", "Command definition as a JSON string, or '-' to read from stdin")
	cmd.Flags().StringVarP(&filePath, "file", "f", "", "Path to a JSON file defining the command")
	cmd.Flags().BoolVar(&overwrite, "overwrite", false, "Overwrite if a command with the same ID already exists")
	cmd.Flags().BoolVar(&jsonOutput, "json-output", false, "Print result as JSON")

	return cmd
}

func readJSONSource(jsonFlag, fileFlag string, stdin io.Reader) ([]byte, error) {
	if strings.TrimSpace(fileFlag) != "" {
		if fileFlag == "-" {
			return io.ReadAll(stdin)
		}
		return os.ReadFile(fileFlag)
	}

	if jsonFlag == "-" {
		return io.ReadAll(stdin)
	}
	if strings.TrimSpace(jsonFlag) != "" {
		return []byte(jsonFlag), nil
	}

	// If neither flag is set, allow piped stdin automatically.
	if f, ok := stdin.(*os.File); ok {
		stat, err := f.Stat()
		if err == nil && (stat.Mode()&os.ModeCharDevice) == 0 {
			data, err := io.ReadAll(stdin)
			if err != nil {
				return nil, err
			}
			if len(strings.TrimSpace(string(data))) > 0 {
				return data, nil
			}
		}
	}

	return nil, fmt.Errorf("no command JSON provided: pass --json '{...}', --file path.json, or pipe JSON via stdin")
}
