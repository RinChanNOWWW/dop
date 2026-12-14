package engine

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/template"

	"github.com/dop-engine/dop/internal/model"
)

// TemplateContext is the data exposed to Go templates inside commands, env, and workdir.
type TemplateContext struct {
	Params map[string]any
	Env    map[string]string
	Home   string
}

// ResolvedParams holds the validated runtime parameter values, a safe redacted copy, and secrets to mask.
type ResolvedParams struct {
	Values   map[string]any
	Redacted map[string]any
	Secrets  []string
}

// ResolveParams validates raw input parameters against cmd.Params, fills defaults, and collects secrets.
func ResolveParams(cmd *model.Command, raw map[string]any) (*ResolvedParams, error) {
	if raw == nil {
		raw = map[string]any{}
	}

	defined := make(map[string]model.Param, len(cmd.Params))
	for _, p := range cmd.Params {
		defined[p.Name] = p
	}
	for k := range raw {
		if _, ok := defined[k]; !ok {
			return nil, fmt.Errorf("unknown parameter %q for command %q", k, cmd.ID)
		}
	}

	values := make(map[string]any, len(cmd.Params))
	redacted := make(map[string]any, len(cmd.Params))
	var secrets []string

	for _, p := range cmd.Params {
		val, provided := raw[p.Name]
		if !provided || val == nil {
			if p.Default != nil {
				val = p.Default
			} else if p.Required {
				return nil, fmt.Errorf("missing required parameter %q", p.Name)
			} else {
				val = zeroValueForType(p.Type)
			}
		}

		coerced, err := coerceParam(p, val)
		if err != nil {
			return nil, fmt.Errorf("parameter %q: %w", p.Name, err)
		}

		// Re-check required strings that were explicitly passed as empty string.
		if p.Required && (p.Type == model.ParamTypeString || p.Type == model.ParamTypeSecret || p.Type == model.ParamTypeEnum) {
			if strings.TrimSpace(fmt.Sprint(coerced)) == "" {
				return nil, fmt.Errorf("required parameter %q cannot be empty", p.Name)
			}
		}

		values[p.Name] = coerced
		if p.Type == model.ParamTypeSecret {
			s := fmt.Sprint(coerced)
			if s != "" {
				secrets = append(secrets, s)
				redacted[p.Name] = "***"
			} else {
				redacted[p.Name] = ""
			}
		} else {
			redacted[p.Name] = coerced
		}
	}

	return &ResolvedParams{
		Values:   values,
		Redacted: redacted,
		Secrets:  secrets,
	}, nil
}

func zeroValueForType(t model.ParamType) any {
	switch t {
	case model.ParamTypeBool:
		return false
	case model.ParamTypeNumber:
		return 0
	default:
		return ""
	}
}

func coerceParam(p model.Param, val any) (any, error) {
	switch p.Type {
	case model.ParamTypeString, model.ParamTypeSecret, "":
		return fmt.Sprint(val), nil

	case model.ParamTypeEnum:
		s := fmt.Sprint(val)
		if !slices.Contains(p.Options, s) {
			return nil, fmt.Errorf("value %q must be one of [%s]", s, strings.Join(p.Options, ", "))
		}
		return s, nil

	case model.ParamTypeBool:
		switch v := val.(type) {
		case bool:
			return v, nil
		case string:
			b, err := strconv.ParseBool(strings.TrimSpace(v))
			if err != nil {
				return nil, fmt.Errorf("invalid bool %q", v)
			}
			return b, nil
		default:
			return nil, fmt.Errorf("expected bool, got %T", val)
		}

	case model.ParamTypeNumber:
		switch v := val.(type) {
		case int:
			return v, nil
		case int64:
			return v, nil
		case float64:
			if v == float64(int64(v)) {
				return int64(v), nil
			}
			return v, nil
		case json.Number:
			if i, err := v.Int64(); err == nil {
				return i, nil
			}
			f, err := v.Float64()
			if err != nil {
				return nil, fmt.Errorf("invalid number %q", v.String())
			}
			return f, nil
		case string:
			s := strings.TrimSpace(v)
			if i, err := strconv.ParseInt(s, 10, 64); err == nil {
				return i, nil
			}
			f, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid number %q", v)
			}
			return f, nil
		default:
			return nil, fmt.Errorf("expected number, got %T", val)
		}

	default:
		return fmt.Sprint(val), nil
	}
}

var templateFuncs = template.FuncMap{
	"shellquote": func(v any) string {
		s := fmt.Sprint(v)
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	},
	"upper": strings.ToUpper,
	"lower": strings.ToLower,
	"trim":  strings.TrimSpace,
}

// RenderTemplate renders a Go template string against TemplateContext.
func RenderTemplate(name, src string, ctx TemplateContext) (string, error) {
	if src == "" {
		return "", nil
	}
	tmpl, err := template.New(name).Funcs(templateFuncs).Option("missingkey=error").Parse(src)
	if err != nil {
		return "", fmt.Errorf("parse template %s: %w", name, err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, ctx); err != nil {
		return "", fmt.Errorf("render template %s: %w", name, err)
	}
	return buf.String(), nil
}

// BuildTemplateContext constructs a TemplateContext with resolved parameters, OS env, and workspace home.
func BuildTemplateContext(params map[string]any, workspaceHome string) TemplateContext {
	envMap := make(map[string]string)
	for _, kv := range os.Environ() {
		if k, v, ok := strings.Cut(kv, "="); ok {
			envMap[k] = v
		}
	}
	return TemplateContext{
		Params: params,
		Env:    envMap,
		Home:   workspaceHome,
	}
}

// MaskSecrets replaces all secret values in text with "***".
func MaskSecrets(text string, secrets []string) string {
	if len(secrets) == 0 || text == "" {
		return text
	}
	masked := text
	for _, s := range secrets {
		if s != "" {
			masked = strings.ReplaceAll(masked, s, "***")
		}
	}
	return masked
}
