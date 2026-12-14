---
name: dop
description: Manage, author, inspect, and execute shortcut commands with the `dop` CLI automation engine. Use this skill whenever the user wants to register a new shortcut command, inspect existing shortcuts, run an automated command with parameters, or review execution history and logs in dop.
---

# `dop` — Agent Guide for Shortcut Command Management

`dop` is a local shortcut command orchestration engine with both a CLI and a Web UI backed by a single workspace directory (default `~/.local/dop`, override with `--home` or `$DOP_HOME`).

- Shortcut definitions are stored as human-readable YAML files in `<workspace>/commands/*.yaml`.
- Execution history, step statuses, and logs are persisted in `<workspace>/dop.db` (SQLite).
- Every CLI read/run subcommand supports `--json` for structured machine-readable output.

---

## 1. Core Workflow for Agents

### Discover existing commands
Always inspect existing commands first to avoid duplicates or to find an existing shortcut that already solves the user's request:
```bash
dop list --json
dop list --group Deploy --json
dop show <command-id> --json
```

### Inspect the creation JSON Schema
Before creating a new command, check the exact schema if you are unsure of any field:
```bash
dop schema
```

### Add or update a command via JSON
Pass a JSON object via `--json`, `--file`, or standard input (`--json -` or piped stdin). Use `--overwrite` when intentionally updating an existing command:
```bash
cat <<'EOF' | dop add --json - --overwrite
{
  "id": "deploy-staging",
  "name": "Deploy Staging Service",
  "group": "Deploy",
  "icon": "🚀",
  "tags": ["deploy", "staging", "release"],
  "description": "Pulls the target Git branch, runs unit tests unless skipped, builds the Go binary, and triggers the staging deployment script. Requires clean git state and SSH access to staging.",
  "usage": "One-click run deploys `main` with tests enabled. Pass `{\"branch\":\"feat/x\",\"skip_test\":true}` to deploy a feature branch quickly without running the test suite.",
  "workdir": "~/projects/my-service",
  "confirm": true,
  "timeout": "10m",
  "params": [
    {
      "name": "branch",
      "label": "Git Branch",
      "description": "Git branch or tag to check out and build.",
      "type": "string",
      "default": "main",
      "required": true,
      "placeholder": "main"
    },
    {
      "name": "env",
      "label": "Target Environment",
      "description": "Deployment target cluster.",
      "type": "enum",
      "options": ["staging", "qa"],
      "default": "staging",
      "required": true
    },
    {
      "name": "skip_test",
      "label": "Skip Tests",
      "description": "Skip `go test ./...` for rapid hotfix verification.",
      "type": "bool",
      "default": false
    }
  ],
  "steps": [
    {
      "id": "checkout",
      "name": "Checkout & Pull Branch",
      "run": "git fetch origin && git checkout {{ shellquote .Params.branch }} && git pull --ff-only"
    },
    {
      "id": "test",
      "name": "Run Unit Tests",
      "run": "if [ \"{{ .Params.skip_test }}\" != \"true\" ]; then go test ./...; else echo 'Tests skipped by parameter'; fi"
    },
    {
      "id": "deploy",
      "name": "Build & Deploy",
      "run": "./scripts/deploy.sh --env {{ shellquote .Params.env }}",
      "timeout": "5m"
    }
  ]
}
EOF
```

### Preview before running (Dry Run)
When parameters are complex or the command has side effects, always verify the rendered shell commands first:
```bash
dop run <command-id> --params '{"branch":"release/1.2"}' --dry-run --json
```

### Execute a command
Pass parameters as a JSON object via `--params` (or `--params-file` / repeatable `-p key=value` overrides). Omit `--params` to run with default values:
```bash
dop run <command-id> --params '{"branch":"main","skip_test":false}' --json
```

### Inspect history and logs
```bash
dop history --command <command-id> --limit 10 --json
dop logs <run-id> --json
```

### Validate & delete commands
```bash
dop validate --json
dop delete <command-id>
```

---

## 2. Authoring Best Practices (IMPORTANT)

When creating a shortcut command for the user, **always write rich, clear, self-documenting metadata** so both humans in the Web UI and future agents immediately understand how to use it safely:

1. **Clear `id` and `name`**:
   - `id`: short lowercase kebab-case slug (`^[a-z0-9][a-z0-9_-]*$`), e.g. `clean-docker-cache`, `backup-postgres`.
   - `name`: concise, action-oriented title for the UI card, e.g. `Clean Docker Build Cache`.
2. **Thorough `description` (required)**:
   - Explain **what** the command does, **prerequisites** (tools, env vars, directories), **side effects** (restarts, file deletions, remote calls), and **expected output**.
3. **Actionable `usage`**:
   - Explain default one-click behavior vs. parameterized runs, and include concrete `--params '{...}'` examples.
4. **Thoughtful `group`, `tags`, and `icon`**:
   - Assign a meaningful `group` (e.g. `Dev`, `Deploy`, `Git`, `Database`, `Ops`, `System`) so cards are neatly organized in the Web UI.
   - Add relevant `tags` for searchability and an appropriate emoji `icon`.
5. **Ergonomic `params` with sensible `default` values**:
   - Provide `default` values whenever safe so the user can trigger the command with a single click on the Web UI card!
   - Give every parameter a human-friendly `label`, a detailed `description`, a `placeholder`, and the right `type` (`string`, `number`, `bool`, `enum`, `secret`).
   - Always use `"type": "enum"` with `"options": [...]` when values come from a fixed set.
   - Always use `"type": "secret"` for API keys, tokens, or passwords — `dop` automatically masks secret values in SQLite and all log outputs.
6. **Safe templating & step decomposition**:
   - Break multi-stage workflows into well-named sequential `steps` (each with a clear `name` and optional `id`) so progress and failure points are obvious.
   - Use `{{ shellquote .Params.<name> }}` when interpolating untrusted or space-containing strings into shell commands.
   - Set `"confirm": true` on any destructive, irreversible, or production-affecting command so the Web UI asks for confirmation before one-click execution.
   - Set reasonable `timeout` values (e.g. `"2m"`, `"10m"`) to prevent runaway processes.

---

## 3. Template Reference

Templates inside `steps[].run`, `workdir`, and `env` values use Go `text/template` with strict key checking (`missingkey=error`):

- `{{ .Params.<name> }}` — resolved parameter value
- `{{ .Env.<VAR> }}` — host environment variable
- `{{ .Home }}` — active `dop` workspace path (e.g. `~/.local/dop`)
- Built-in helper functions: `shellquote`, `upper`, `lower`, `trim`
