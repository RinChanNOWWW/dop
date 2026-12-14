package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dop-engine/dop/internal/model"
	"gopkg.in/yaml.v3"
)

var (
	ErrCommandNotFound      = errors.New("command not found")
	ErrCommandAlreadyExists = errors.New("command already exists")
)

// Repository defines command storage operations (extensible for project-scoped or remote repos later).
type Repository interface {
	List() ([]*model.Command, error)
	Get(id string) (*model.Command, error)
	Save(cmd *model.Command, overwrite bool) (string, error)
	Delete(id string) error
	ValidateAll() ([]ValidationIssue, error)
}

// ValidationIssue describes a problem found in a specific YAML command file.
type ValidationIssue struct {
	File  string `json:"file"`
	Error string `json:"error"`
}

// FileRepository stores commands as YAML files under a directory (<workspace>/commands).
type FileRepository struct {
	dir string
}

// NewFileRepository returns a YAML-backed command repository rooted at dir.
func NewFileRepository(dir string) *FileRepository {
	return &FileRepository{dir: dir}
}

// Dir returns the commands directory path.
func (r *FileRepository) Dir() string {
	return r.dir
}

// List loads all valid YAML commands from the commands directory, sorted by group then name.
func (r *FileRepository) List() ([]*model.Command, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []*model.Command{}, nil
		}
		return nil, fmt.Errorf("read commands directory %s: %w", r.dir, err)
	}

	var commands []*model.Command
	seen := make(map[string]string)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !isYAMLFile(name) {
			continue
		}
		fullPath := filepath.Join(r.dir, name)
		cmd, err := LoadFile(fullPath)
		if err != nil {
			return nil, fmt.Errorf("load %s: %w", fullPath, err)
		}
		if prev, dup := seen[cmd.ID]; dup {
			return nil, fmt.Errorf("duplicate command id %q in %s and %s", cmd.ID, prev, fullPath)
		}
		seen[cmd.ID] = fullPath
		commands = append(commands, cmd)
	}

	sort.Slice(commands, func(i, j int) bool {
		gi, gj := strings.ToLower(commands[i].EffectiveGroup()), strings.ToLower(commands[j].EffectiveGroup())
		if gi != gj {
			return gi < gj
		}
		ni, nj := strings.ToLower(commands[i].Name), strings.ToLower(commands[j].Name)
		if ni != nj {
			return ni < nj
		}
		return commands[i].ID < commands[j].ID
	})

	return commands, nil
}

// Get fetches a single command by its ID.
func (r *FileRepository) Get(id string) (*model.Command, error) {
	// Fast path: check <id>.yaml / <id>.yml directly.
	for _, ext := range []string{".yaml", ".yml"} {
		candidate := filepath.Join(r.dir, id+ext)
		if _, err := os.Stat(candidate); err == nil {
			cmd, err := LoadFile(candidate)
			if err != nil {
				return nil, fmt.Errorf("load %s: %w", candidate, err)
			}
			if cmd.ID == id {
				return cmd, nil
			}
		}
	}

	// Fallback scan in case a hand-written YAML filename differs from its `id` field.
	commands, err := r.List()
	if err != nil {
		return nil, err
	}
	for _, cmd := range commands {
		if cmd.ID == id {
			return cmd, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrCommandNotFound, id)
}

// Save validates cmd and persists it as a clean YAML file (<dir>/<id>.yaml).
func (r *FileRepository) Save(cmd *model.Command, overwrite bool) (string, error) {
	if err := NormalizeAndValidate(cmd); err != nil {
		return "", err
	}
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return "", fmt.Errorf("create commands directory: %w", err)
	}

	targetPath := filepath.Join(r.dir, cmd.ID+".yaml")

	existing, err := r.Get(cmd.ID)
	if err == nil && existing != nil {
		if !overwrite {
			return "", fmt.Errorf("%w: %s (use --overwrite to replace)", ErrCommandAlreadyExists, cmd.ID)
		}
		if existing.SourcePath != "" {
			targetPath = existing.SourcePath
		}
	} else if err != nil && !errors.Is(err, ErrCommandNotFound) {
		return "", err
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(cmd); err != nil {
		return "", fmt.Errorf("encode command yaml: %w", err)
	}
	_ = enc.Close()

	// Atomic write via temp file in the same directory.
	tmpFile, err := os.CreateTemp(r.dir, ".dop-cmd-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temp yaml file: %w", err)
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(buf.Bytes()); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("write temp yaml file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("close temp yaml file: %w", err)
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("chmod temp yaml file: %w", err)
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("commit yaml file %s: %w", targetPath, err)
	}

	cmd.SourcePath = targetPath
	return targetPath, nil
}

// Delete removes the YAML file for the command with the given ID.
func (r *FileRepository) Delete(id string) error {
	cmd, err := r.Get(id)
	if err != nil {
		return err
	}
	if err := os.Remove(cmd.SourcePath); err != nil {
		return fmt.Errorf("delete command file %s: %w", cmd.SourcePath, err)
	}
	return nil
}

// ValidateAll checks every YAML file in the directory and returns all issues found.
func (r *FileRepository) ValidateAll() ([]ValidationIssue, error) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	var issues []ValidationIssue
	seen := make(map[string]string)

	for _, entry := range entries {
		if entry.IsDir() || !isYAMLFile(entry.Name()) {
			continue
		}
		fullPath := filepath.Join(r.dir, entry.Name())
		cmd, err := LoadFile(fullPath)
		if err != nil {
			issues = append(issues, ValidationIssue{File: fullPath, Error: err.Error()})
			continue
		}
		if prev, dup := seen[cmd.ID]; dup {
			issues = append(issues, ValidationIssue{
				File:  fullPath,
				Error: fmt.Sprintf("duplicate command id %q (already defined in %s)", cmd.ID, prev),
			})
			continue
		}
		seen[cmd.ID] = fullPath
	}
	return issues, nil
}

// LoadFile parses and validates a single YAML command file.
func LoadFile(path string) (*model.Command, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cmd model.Command
	if err := yaml.Unmarshal(raw, &cmd); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}
	if err := NormalizeAndValidate(&cmd); err != nil {
		return nil, err
	}
	cmd.SourcePath = path
	if stat, err := os.Stat(path); err == nil {
		cmd.UpdatedAt = stat.ModTime().UTC()
	}
	return &cmd, nil
}

// ParseCommandJSON parses a JSON command schema into a validated Command.
func ParseCommandJSON(data []byte) (*model.Command, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var cmd model.Command
	if err := dec.Decode(&cmd); err != nil {
		return nil, fmt.Errorf("parse command json: %w", err)
	}
	if err := NormalizeAndValidate(&cmd); err != nil {
		return nil, err
	}
	return &cmd, nil
}

// EnsureDefaultExample creates a helpful starter command if the commands directory has no YAML files yet.
func (r *FileRepository) EnsureDefaultExample() error {
	if err := os.MkdirAll(r.dir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() && isYAMLFile(e.Name()) {
			return nil
		}
	}

	example := &model.Command{
		ID:          "hello-dop",
		Name:        "System Quick Check",
		Description: "Prints a greeting, current host/user info, and workspace status to verify dop is working properly.",
		Usage:       "Click the card to run immediately with default parameters, or open details to customize the greeting target and verbosity.",
		Group:       "Examples",
		Tags:        []string{"demo", "diagnostics", "system"},
		Icon:        "⚡",
		Params: []model.Param{
			{
				Name:        "target",
				Label:       "Target Name",
				Description: "Name to greet in the first step.",
				Type:        model.ParamTypeString,
				Default:     "World",
				Required:    true,
				Placeholder: "e.g. Alice",
			},
			{
				Name:        "detail",
				Label:       "Show System Info",
				Description: "Include OS, architecture, and current timestamp details.",
				Type:        model.ParamTypeBool,
				Default:     true,
			},
		},
		Steps: []model.Step{
			{
				ID:   "greet",
				Name: "Print Greeting",
				Run:  `echo "Hello, {{ .Params.target }}! Welcome to dop."`,
			},
			{
				ID:   "sysinfo",
				Name: "Inspect Environment",
				Run:  `if [ "{{ .Params.detail }}" = "true" ]; then echo "Host: $(hostname)"; echo "User: $(whoami)"; echo "Date: $(date '+%Y-%m-%d %H:%M:%S')"; else echo "Detailed system info skipped."; fi`,
			},
		},
	}

	_, err = r.Save(example, false)
	return err
}

func isYAMLFile(name string) bool {
	lower := strings.ToLower(name)
	return (strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml")) && !strings.HasPrefix(name, ".")
}
