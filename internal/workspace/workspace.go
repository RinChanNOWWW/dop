package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	EnvHome = "DOP_HOME"
)

// Workspace encapsulates the single data directory layout for dop (default ~/.local/dop).
type Workspace struct {
	Root string
}

// Resolve returns a Workspace for the provided home path, falling back to $DOP_HOME, then ~/.local/dop.
func Resolve(explicitHome string) (*Workspace, error) {
	dir := strings.TrimSpace(explicitHome)
	if dir == "" {
		dir = strings.TrimSpace(os.Getenv(EnvHome))
	}
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve user home directory: %w", err)
		}
		dir = filepath.Join(home, ".local", "dop")
	}
	expanded, err := ExpandPath(dir)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return nil, fmt.Errorf("resolve absolute workspace path: %w", err)
	}
	return &Workspace{Root: abs}, nil
}

// Ensure creates the workspace directory and its required subdirectories if they do not exist.
func (w *Workspace) Ensure() error {
	dirs := []string{
		w.Root,
		w.CommandsDir(),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create workspace directory %s: %w", d, err)
		}
	}
	return nil
}

// DBPath returns the SQLite database path inside the workspace.
func (w *Workspace) DBPath() string {
	return filepath.Join(w.Root, "dop.db")
}

// CommandsDir returns the YAML commands directory inside the workspace.
func (w *Workspace) CommandsDir() string {
	return filepath.Join(w.Root, "commands")
}

// LockPath returns the exclusive serve lock file path inside the workspace.
func (w *Workspace) LockPath() string {
	return filepath.Join(w.Root, "serve.lock")
}

// ExpandPath expands a leading "~" to the current user's home directory.
func ExpandPath(p string) (string, error) {
	if p == "" {
		return "", nil
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("expand ~: %w", err)
		}
		if p == "~" {
			return home, nil
		}
		return filepath.Join(home, p[2:]), nil
	}
	return p, nil
}
