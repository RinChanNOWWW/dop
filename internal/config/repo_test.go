package config

import (
	"errors"
	"testing"
)

func TestFileRepositorySaveLoadDelete(t *testing.T) {
	repo := NewFileRepository(t.TempDir())

	rawJSON := `{
		"id": "deploy-demo",
		"name": "Deploy Demo",
		"group": "Deploy",
		"description": "Builds and deploys demo app.",
		"usage": "Pass env=staging or env=prod.",
		"confirm": true,
		"params": [
			{"name": "env", "type": "enum", "options": ["staging", "prod"], "default": "staging", "required": true},
			{"name": "token", "type": "secret", "required": false}
		],
		"steps": [
			{"name": "Print env", "run": "echo {{ .Params.env }}"}
		]
	}`

	cmd, err := ParseCommandJSON([]byte(rawJSON))
	if err != nil {
		t.Fatalf("ParseCommandJSON failed: %v", err)
	}

	path, err := repo.Save(cmd, false)
	if err != nil {
		t.Fatalf("Save failed: %v", err)
	}
	if path == "" {
		t.Fatal("expected non-empty saved path")
	}

	// Duplicate save without overwrite must fail.
	if _, err := repo.Save(cmd, false); !errors.Is(err, ErrCommandAlreadyExists) {
		t.Fatalf("expected ErrCommandAlreadyExists, got %v", err)
	}

	// Overwrite succeeds.
	cmd.Name = "Deploy Demo v2"
	if _, err := repo.Save(cmd, true); err != nil {
		t.Fatalf("overwrite Save failed: %v", err)
	}

	loaded, err := repo.Get("deploy-demo")
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	if loaded.Name != "Deploy Demo v2" || len(loaded.Steps) != 1 || loaded.Steps[0].ID != "step-1" {
		t.Fatalf("unexpected loaded command: %+v", loaded)
	}

	list, err := repo.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 command in List, got len=%d err=%v", len(list), err)
	}

	if err := repo.Delete("deploy-demo"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if _, err := repo.Get("deploy-demo"); !errors.Is(err, ErrCommandNotFound) {
		t.Fatalf("expected ErrCommandNotFound after delete, got %v", err)
	}
}

func TestValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		json string
	}{
		{
			name: "invalid id",
			json: `{"id":"Bad ID","name":"x","description":"y","steps":[{"run":"echo hi"}]}`,
		},
		{
			name: "missing description",
			json: `{"id":"ok-id","name":"x","steps":[{"run":"echo hi"}]}`,
		},
		{
			name: "enum default not in options",
			json: `{"id":"ok-id","name":"x","description":"y","params":[{"name":"e","type":"enum","options":["a","b"],"default":"c"}],"steps":[{"run":"echo {{ .Params.e }}"}]}`,
		},
		{
			name: "invalid template syntax",
			json: `{"id":"ok-id","name":"x","description":"y","steps":[{"run":"echo {{ .Params.x"}]}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseCommandJSON([]byte(tc.json)); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}
}
