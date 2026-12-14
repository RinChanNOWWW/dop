package model

import "time"

// ParamType defines the supported parameter types for shortcut commands.
type ParamType string

const (
	ParamTypeString ParamType = "string"
	ParamTypeNumber ParamType = "number"
	ParamTypeBool   ParamType = "bool"
	ParamTypeEnum   ParamType = "enum"
	ParamTypeSecret ParamType = "secret"
)

// RunnerType defines the execution runner for a step.
// Initially only "shell" is implemented, keeping extensibility for future runners (http, ssh, etc.).
type RunnerType string

const (
	RunnerTypeShell RunnerType = "shell"
)

// Scope defines where a command lives. Initially global, extensible to project scopes.
const (
	ScopeGlobal = "global"
)

// Command defines a shortcut command and its sequential execution steps.
type Command struct {
	ID          string            `yaml:"id" json:"id"`
	Name        string            `yaml:"name" json:"name"`
	Description string            `yaml:"description" json:"description"`
	Usage       string            `yaml:"usage,omitempty" json:"usage,omitempty"`
	Group       string            `yaml:"group,omitempty" json:"group,omitempty"`
	Tags        []string          `yaml:"tags,omitempty" json:"tags,omitempty"`
	Icon        string            `yaml:"icon,omitempty" json:"icon,omitempty"`
	Scope       string            `yaml:"scope,omitempty" json:"scope,omitempty"`
	Workdir     string            `yaml:"workdir,omitempty" json:"workdir,omitempty"`
	Shell       string            `yaml:"shell,omitempty" json:"shell,omitempty"`
	Env         map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	Confirm     bool              `yaml:"confirm,omitempty" json:"confirm,omitempty"`
	Timeout     string            `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	Params      []Param           `yaml:"params,omitempty" json:"params,omitempty"`
	Steps       []Step            `yaml:"steps" json:"steps"`

	// Runtime-populated metadata (not persisted in YAML).
	SourcePath string    `yaml:"-" json:"source_path,omitempty"`
	UpdatedAt  time.Time `yaml:"-" json:"updated_at,omitempty"`
}

// Param defines an input parameter for a command.
type Param struct {
	Name        string    `yaml:"name" json:"name"`
	Label       string    `yaml:"label,omitempty" json:"label,omitempty"`
	Description string    `yaml:"description,omitempty" json:"description,omitempty"`
	Type        ParamType `yaml:"type,omitempty" json:"type,omitempty"`
	Default     any       `yaml:"default,omitempty" json:"default,omitempty"`
	Required    bool      `yaml:"required,omitempty" json:"required,omitempty"`
	Options     []string  `yaml:"options,omitempty" json:"options,omitempty"`
	Placeholder string    `yaml:"placeholder,omitempty" json:"placeholder,omitempty"`
}

// Step defines a single execution unit in a command's sequential pipeline.
type Step struct {
	ID              string            `yaml:"id,omitempty" json:"id,omitempty"`
	Name            string            `yaml:"name,omitempty" json:"name,omitempty"`
	Type            RunnerType        `yaml:"type,omitempty" json:"type,omitempty"`
	Run             string            `yaml:"run" json:"run"`
	Workdir         string            `yaml:"workdir,omitempty" json:"workdir,omitempty"`
	Shell           string            `yaml:"shell,omitempty" json:"shell,omitempty"`
	Env             map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	Timeout         string            `yaml:"timeout,omitempty" json:"timeout,omitempty"`
	ContinueOnError bool              `yaml:"continue_on_error,omitempty" json:"continue_on_error,omitempty"`
}

// CommandSummary combines a Command with its latest run info for UI cards.
type CommandSummary struct {
	Command
	LastRun *Run `json:"last_run,omitempty"`
}

// CanQuickRun reports whether the command can be executed immediately using only default parameter values.
func (c *Command) CanQuickRun() bool {
	for _, p := range c.Params {
		if p.Required && p.Default == nil {
			return false
		}
	}
	return true
}

// EffectiveGroup returns the command's group or "General" if unset.
func (c *Command) EffectiveGroup() string {
	if c.Group == "" {
		return "General"
	}
	return c.Group
}

// CommandJSONSchema returns the JSON Schema (Draft 2020-12) describing a valid dop Command definition.
func CommandJSONSchema() map[string]any {
	return map[string]any{
		"$schema":     "https://json-schema.org/draft/2020-12/schema",
		"title":       "dop Command Definition",
		"description": "Schema for defining a dop shortcut command via JSON or YAML.",
		"type":        "object",
		"required":    []string{"id", "name", "description", "steps"},
		"properties": map[string]any{
			"id": map[string]any{
				"type":        "string",
				"pattern":     "^[a-z0-9][a-z0-9_-]*$",
				"description": "Unique slug identifier (lowercase alphanumeric, hyphens, underscores). Used in `dop run <id>`.",
			},
			"name": map[string]any{
				"type":        "string",
				"minLength":   1,
				"description": "Human-friendly display title shown on UI cards and CLI lists.",
			},
			"description": map[string]any{
				"type":        "string",
				"minLength":   1,
				"description": "Detailed description of what the command does, prerequisites, side effects, and expected results.",
			},
			"usage": map[string]any{
				"type":        "string",
				"description": "Detailed usage guide, parameter notes, and invocation examples.",
			},
			"group": map[string]any{
				"type":        "string",
				"default":     "General",
				"description": "Logical category for organizing command cards (e.g., Deploy, Dev, Ops, Git, Database).",
			},
			"tags": map[string]any{
				"type":        "array",
				"items":       map[string]any{"type": "string"},
				"description": "Searchable keywords/tags.",
			},
			"icon": map[string]any{
				"type":        "string",
				"description": "Optional emoji or short icon identifier for the UI card (e.g., 🚀, 🧹, 🔍).",
			},
			"workdir": map[string]any{
				"type":        "string",
				"description": "Default working directory for steps. Supports `~` and Go template syntax `{{ .Params.xxx }}`.",
			},
			"shell": map[string]any{
				"type":        "string",
				"description": "Shell executable (defaults to user's $SHELL or /bin/sh).",
			},
			"env": map[string]any{
				"type":                 "object",
				"additionalProperties": map[string]any{"type": "string"},
				"description":          "Command-level environment variables. Values support Go templates.",
			},
			"confirm": map[string]any{
				"type":        "boolean",
				"default":     false,
				"description": "Set true for destructive or high-impact commands to require confirmation in Web UI.",
			},
			"timeout": map[string]any{
				"type":        "string",
				"description": "Overall execution timeout as a Go duration string (e.g., 30s, 5m, 1h).",
			},
			"params": map[string]any{
				"type":        "array",
				"description": "Typed input parameters referenced in steps via `{{ .Params.<name> }}`.",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"name"},
					"properties": map[string]any{
						"name": map[string]any{
							"type":        "string",
							"pattern":     "^[a-zA-Z_][a-zA-Z0-9_]*$",
							"description": "Parameter identifier used in templates (`{{ .Params.<name> }}`).",
						},
						"label": map[string]any{
							"type":        "string",
							"description": "Human-friendly label for UI forms.",
						},
						"description": map[string]any{
							"type":        "string",
							"description": "Detailed explanation of what this parameter controls and valid values.",
						},
						"type": map[string]any{
							"type":        "string",
							"enum":        []string{"string", "number", "bool", "enum", "secret"},
							"default":     "string",
							"description": "Parameter data type. Use `secret` for tokens/passwords so logs auto-mask the value.",
						},
						"default": map[string]any{
							"description": "Default value used for one-click quick runs or when omitted in CLI.",
						},
						"required": map[string]any{
							"type":        "boolean",
							"default":     false,
							"description": "Whether the parameter must be supplied if no default exists.",
						},
						"options": map[string]any{
							"type":        "array",
							"items":       map[string]any{"type": "string"},
							"description": "Allowed choices when `type` is `enum`.",
						},
						"placeholder": map[string]any{
							"type":        "string",
							"description": "Input placeholder hint in Web UI.",
						},
					},
				},
			},
			"steps": map[string]any{
				"type":        "array",
				"minItems":    1,
				"description": "Ordered list of sequential steps to execute.",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"run"},
					"properties": map[string]any{
						"id": map[string]any{
							"type":        "string",
							"description": "Optional step ID (auto-assigned step-1, step-2, ... if omitted).",
						},
						"name": map[string]any{
							"type":        "string",
							"description": "Clear display name for this step.",
						},
						"type": map[string]any{
							"type":        "string",
							"enum":        []string{"shell"},
							"default":     "shell",
							"description": "Step runner type (currently `shell`).",
						},
						"run": map[string]any{
							"type":        "string",
							"minLength":   1,
							"description": "Shell command or script to execute. Supports `{{ .Params.<name> }}` templates.",
						},
						"workdir": map[string]any{
							"type":        "string",
							"description": "Step-level working directory override.",
						},
						"shell": map[string]any{
							"type":        "string",
							"description": "Step-level shell override.",
						},
						"env": map[string]any{
							"type":                 "object",
							"additionalProperties": map[string]any{"type": "string"},
							"description":          "Step-level environment variables merged on top of command env.",
						},
						"timeout": map[string]any{
							"type":        "string",
							"description": "Step-level timeout (Go duration string, e.g. 2m).",
						},
						"continue_on_error": map[string]any{
							"type":        "boolean",
							"default":     false,
							"description": "If true, proceed to the next step even if this step exits non-zero.",
						},
					},
				},
			},
		},
	}
}
