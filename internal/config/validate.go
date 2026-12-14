package config

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/dop-engine/dop/internal/model"
)

var (
	commandIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	paramNamePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)
)

// NormalizeAndValidate fills sensible defaults on cmd and validates its structure, parameters, and templates.
func NormalizeAndValidate(cmd *model.Command) error {
	if cmd == nil {
		return errors.New("command is nil")
	}

	cmd.ID = strings.TrimSpace(cmd.ID)
	cmd.Name = strings.TrimSpace(cmd.Name)
	cmd.Description = strings.TrimSpace(cmd.Description)
	cmd.Usage = strings.TrimSpace(cmd.Usage)
	cmd.Group = strings.TrimSpace(cmd.Group)
	cmd.Scope = strings.TrimSpace(cmd.Scope)

	var errs []string

	if cmd.ID == "" {
		errs = append(errs, "id is required")
	} else if !commandIDPattern.MatchString(cmd.ID) {
		errs = append(errs, fmt.Sprintf("id %q must match ^[a-z0-9][a-z0-9_-]*$", cmd.ID))
	}

	if cmd.Name == "" {
		errs = append(errs, "name is required")
	}

	if cmd.Description == "" {
		errs = append(errs, "description is required (please describe what this command does)")
	}

	if cmd.Group == "" {
		cmd.Group = "General"
	}
	if cmd.Scope == "" {
		cmd.Scope = model.ScopeGlobal
	}

	if cmd.Timeout != "" {
		if d, err := time.ParseDuration(cmd.Timeout); err != nil || d <= 0 {
			errs = append(errs, fmt.Sprintf("invalid command timeout %q: must be a positive Go duration (e.g. 30s, 5m)", cmd.Timeout))
		}
	}

	if err := validateTemplate("workdir", cmd.Workdir); err != nil {
		errs = append(errs, err.Error())
	}
	for k, v := range cmd.Env {
		if err := validateTemplate("env."+k, v); err != nil {
			errs = append(errs, err.Error())
		}
	}

	seenParams := make(map[string]struct{}, len(cmd.Params))
	for i := range cmd.Params {
		p := &cmd.Params[i]
		p.Name = strings.TrimSpace(p.Name)
		p.Label = strings.TrimSpace(p.Label)
		p.Description = strings.TrimSpace(p.Description)

		if p.Name == "" {
			errs = append(errs, fmt.Sprintf("params[%d].name is required", i))
			continue
		}
		if !paramNamePattern.MatchString(p.Name) {
			errs = append(errs, fmt.Sprintf("params[%d].name %q must match ^[a-zA-Z_][a-zA-Z0-9_]*$", i, p.Name))
		}
		if _, exists := seenParams[p.Name]; exists {
			errs = append(errs, fmt.Sprintf("duplicate parameter name %q", p.Name))
		}
		seenParams[p.Name] = struct{}{}

		if p.Type == "" {
			p.Type = model.ParamTypeString
		}
		switch p.Type {
		case model.ParamTypeString, model.ParamTypeNumber, model.ParamTypeBool, model.ParamTypeEnum, model.ParamTypeSecret:
		default:
			errs = append(errs, fmt.Sprintf("param %q has unsupported type %q (supported: string, number, bool, enum, secret)", p.Name, p.Type))
		}

		if p.Type == model.ParamTypeEnum {
			if len(p.Options) == 0 {
				errs = append(errs, fmt.Sprintf("enum param %q must define at least one option", p.Name))
			}
		}

		if p.Default != nil {
			if err := validateParamValue(p, p.Default); err != nil {
				errs = append(errs, fmt.Sprintf("param %q default value invalid: %v", p.Name, err))
			}
		}
	}

	if len(cmd.Steps) == 0 {
		errs = append(errs, "steps must contain at least one step")
	}

	seenSteps := make(map[string]struct{}, len(cmd.Steps))
	for i := range cmd.Steps {
		s := &cmd.Steps[i]
		s.ID = strings.TrimSpace(s.ID)
		s.Name = strings.TrimSpace(s.Name)
		s.Run = strings.TrimSpace(s.Run)

		if s.ID == "" {
			s.ID = fmt.Sprintf("step-%d", i+1)
		}
		if _, exists := seenSteps[s.ID]; exists {
			errs = append(errs, fmt.Sprintf("duplicate step id %q", s.ID))
		}
		seenSteps[s.ID] = struct{}{}

		if s.Name == "" {
			s.Name = fmt.Sprintf("Step %d", i+1)
		}
		if s.Type == "" {
			s.Type = model.RunnerTypeShell
		}
		if s.Type != model.RunnerTypeShell {
			errs = append(errs, fmt.Sprintf("step %q has unsupported runner type %q (currently supported: shell)", s.Name, s.Type))
		}
		if s.Run == "" {
			errs = append(errs, fmt.Sprintf("step %q run command is required", s.Name))
		} else if err := validateTemplate(fmt.Sprintf("steps[%d].run", i), s.Run); err != nil {
			errs = append(errs, err.Error())
		}
		if s.Timeout != "" {
			if d, err := time.ParseDuration(s.Timeout); err != nil || d <= 0 {
				errs = append(errs, fmt.Sprintf("step %q has invalid timeout %q", s.Name, s.Timeout))
			}
		}
		if err := validateTemplate(fmt.Sprintf("steps[%d].workdir", i), s.Workdir); err != nil {
			errs = append(errs, err.Error())
		}
		for k, v := range s.Env {
			if err := validateTemplate(fmt.Sprintf("steps[%d].env.%s", i, k), v); err != nil {
				errs = append(errs, err.Error())
			}
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("invalid command definition: %s", strings.Join(errs, "; "))
	}
	return nil
}

func validateTemplate(field, src string) error {
	if src == "" {
		return nil
	}
	if _, err := template.New(field).Parse(src); err != nil {
		return fmt.Errorf("invalid template in %s: %w", field, err)
	}
	return nil
}

func validateParamValue(p *model.Param, val any) error {
	switch p.Type {
	case model.ParamTypeString, model.ParamTypeSecret:
		return nil
	case model.ParamTypeEnum:
		s := fmt.Sprint(val)
		if !slices.Contains(p.Options, s) {
			return fmt.Errorf("%q is not in allowed options %v", s, p.Options)
		}
		return nil
	case model.ParamTypeBool:
		switch v := val.(type) {
		case bool:
			return nil
		case string:
			if _, err := strconv.ParseBool(v); err != nil {
				return fmt.Errorf("%q is not a valid bool", v)
			}
			return nil
		default:
			return fmt.Errorf("expected bool, got %T", val)
		}
	case model.ParamTypeNumber:
		switch v := val.(type) {
		case int, int64, int32, float64, float32:
			return nil
		case string:
			if _, err := strconv.ParseFloat(v, 64); err != nil {
				return fmt.Errorf("%q is not a valid number", v)
			}
			return nil
		default:
			return fmt.Errorf("expected number, got %T", val)
		}
	default:
		return nil
	}
}
