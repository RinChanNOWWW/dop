package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/dop-engine/dop/internal/config"
	"github.com/dop-engine/dop/internal/engine"
	"github.com/dop-engine/dop/internal/store"
	"github.com/dop-engine/dop/internal/version"
	"github.com/dop-engine/dop/internal/workspace"
	"github.com/spf13/cobra"
)

// ExitCodeError allows a CLI command to exit with a specific non-zero status code
// (for example, propagating a failed shortcut command's exit code) without duplicate error prints.
type ExitCodeError struct {
	Code int
	Err  error
}

func (e *ExitCodeError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

func (e *ExitCodeError) Unwrap() error {
	return e.Err
}

// App holds shared CLI configuration across subcommands.
type App struct {
	HomeDir string
	Out     io.Writer
	ErrOut  io.Writer
}

type runtimeDeps struct {
	ws     *workspace.Workspace
	repo   *config.FileRepository
	store  *store.Store
	engine *engine.Engine
}

func (d *runtimeDeps) Close() {
	if d != nil && d.store != nil {
		_ = d.store.Close()
	}
}

func (a *App) openWorkspace() (*workspace.Workspace, *config.FileRepository, error) {
	ws, err := workspace.Resolve(a.HomeDir)
	if err != nil {
		return nil, nil, err
	}
	if err := ws.Ensure(); err != nil {
		return nil, nil, err
	}
	return ws, config.NewFileRepository(ws.CommandsDir()), nil
}

func (a *App) openRuntime() (*runtimeDeps, error) {
	ws, repo, err := a.openWorkspace()
	if err != nil {
		return nil, err
	}
	st, err := store.Open(ws.DBPath())
	if err != nil {
		return nil, err
	}
	eng := engine.New(st, ws.Root)
	return &runtimeDeps{
		ws:     ws,
		repo:   repo,
		store:  st,
		engine: eng,
	}, nil
}

// NewRootCmd constructs the top-level `dop` CLI command tree.
func NewRootCmd() *cobra.Command {
	app := &App{
		Out:    os.Stdout,
		ErrOut: os.Stderr,
	}

	root := &cobra.Command{
		Use:           "dop",
		Short:         "Shortcut command automation engine (CLI + Web UI)",
		Long:          "dop is a local shortcut command engine that lets you define, organize, and run multi-step shell workflows from both the CLI and an ergonomic Web UI.",
		Version:       version.Full(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate("{{.Version}}\n")

	root.PersistentFlags().StringVar(&app.HomeDir, "home", "", "dop workspace directory (default $DOP_HOME or ~/.local/dop)")

	root.AddCommand(
		newAddCmd(app),
		newListCmd(app),
		newShowCmd(app),
		newDeleteCmd(app),
		newValidateCmd(app),
		newSchemaCmd(app),
		newRunCmd(app),
		newHistoryCmd(app),
		newLogsCmd(app),
		newServeCmd(app),
		newSkillCmd(app),
		newVersionCmd(app),
	)

	return root
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}
