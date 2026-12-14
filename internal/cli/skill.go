package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/dop-engine/dop/internal/workspace"
	"github.com/dop-engine/dop/skills"
	"github.com/spf13/cobra"
)

func newSkillCmd(app *App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skill",
		Short: "Print or install the built-in Agent SKILL.md for dop",
		Long: `Outputs the built-in SKILL.md instructing AI agents how to discover, author, validate, and run dop shortcut commands.

Use 'dop skill install' to install it into your local agent skills directory (~/.agents/skills/dop/SKILL.md).`,
		RunE: func(c *cobra.Command, args []string) error {
			_, err := fmt.Fprint(app.Out, skills.SkillMarkdown)
			return err
		},
	}

	var targetDir string
	installCmd := &cobra.Command{
		Use:   "install",
		Short: "Install the built-in dop SKILL.md into an agent skills directory",
		RunE: func(c *cobra.Command, args []string) error {
			dir := targetDir
			if dir == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return err
				}
				dir = filepath.Join(home, ".agents", "skills", "dop")
			} else {
				var err error
				dir, err = workspace.ExpandPath(dir)
				if err != nil {
					return err
				}
			}

			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("create skill directory %s: %w", dir, err)
			}
			dest := filepath.Join(dir, "SKILL.md")
			if err := os.WriteFile(dest, []byte(skills.SkillMarkdown), 0o644); err != nil {
				return fmt.Errorf("write SKILL.md: %w", err)
			}
			fmt.Fprintf(app.Out, "Installed dop agent skill to %s\n", dest)
			return nil
		},
	}
	installCmd.Flags().StringVar(&targetDir, "dir", "", "Target directory (default ~/.agents/skills/dop)")
	cmd.AddCommand(installCmd)

	return cmd
}
