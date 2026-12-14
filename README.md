# dop — Shortcut Command Automation Engine

`dop` 是一个单二进制交付的快捷指令自动化引擎（Go + SQLite + 内嵌 React Web UI）。支持在 CLI 和卡片式 Web 界面中定义、管理和执行多步串行 Shell 指令，并对 AI Agent 友好（内置 `SKILL.md` 与全套 `--json` 接口）。

## 核心特性

- **统一工作目录**：所有数据存放于单一目录（默认 `~/.local/dop`，可通过 `--home` 或 `$DOP_HOME` 指定）：
  - `commands/*.yaml` — 手写或 CLI 生成的声明式快捷指令定义
  - `dop.db` — 本地 SQLite（WAL 模式）存储全部执行历史、步骤状态与日志
  - `serve.lock` — 基于 OS `flock` 的独占锁，确保同一份数据目录同时仅允许一个 `dop serve` 实例
- **多步串行与参数化模板**：支持 `string` / `number` / `bool` / `enum` / `secret` 类型参数与默认值，`{{ .Params.xxx }}` 模板渲染与 `shellquote` 安全转义；`secret` 参数在数据库和日志中自动脱敏。
- **CLI & Agent 友好**：
  - `dop add --json '{...}'`（支持 `--file` / stdin 管道）快速创建指令
  - `dop run <id> --params '{...}'` 支持 JSON 传参、`-p k=v` 覆盖、`--dry-run` 预览与 `--json` 结构化输出
  - 内置 Agent 技能：`dop skill` 查看、`dop skill install` 一键安装到 `~/.agents/skills/dop/SKILL.md`
- **人体工学卡片 Web UI**：
  - 单击指令卡片即按默认参数一键运行（高影响操作支持 `confirm: true` 二次确认）
  - 点击卡片上的「参数 / 详情」展开侧边抽屉，查看详细用法并填写自定义参数运行
  - 实时 SSE 终端日志流（支持 ANSI 彩色输出、步骤切换、停止运行、再次运行）与 CLI/Web 统一执行历史
- **开箱即用的后台服务**：提供 macOS `launchd` plist 与 Linux `systemd` unit，通过 `make install` 一键构建并安装。

## 快速开始

### 构建与一键安装

```bash
# 查看所有 Make 命令
make help

# 仅构建到 bin/dop（自动构建前端并内嵌到 Go 单二进制）
make build

# 一键安装：构建 + 安装到 ~/.local/bin/dop + 安装 Agent SKILL + 注册启动后台服务
make install

# 仅安装二进制与 Skill（不注册后台服务）
make install SKIP_SERVICE=1

# 服务器部署（监听全网卡 + 启用 Bearer Token 认证）
make install DOP_HOST=0.0.0.0 DOP_PORT=8765 DOP_AUTH_TOKEN=your-secret-token
```

### 常用 CLI 命令

```bash
# 查看指令 JSON Schema
dop schema

# 通过 JSON 快速添加指令
dop add --json '{
  "id": "git-status",
  "name": "Git 状态检查",
  "group": "Git",
  "icon": "🌿",
  "description": "检查目标仓库当前分支、工作区变更与最近提交。",
  "usage": "默认检查当前目录，也可传入 repo 路径参数。",
  "params": [
    {"name": "repo", "label": "仓库路径", "type": "string", "default": ".", "description": "Git 仓库目录"}
  ],
  "steps": [
    {"name": "查看状态", "run": "git -C {{ shellquote .Params.repo }} status -sb"},
    {"name": "最近提交", "run": "git -C {{ shellquote .Params.repo }} log -n 5 --oneline"}
  ]
}'

# 查看所有指令 / 指令详情
dop list
dop show git-status

# 以默认参数运行 / 以 JSON 传参运行 / Dry-Run 预览
dop run git-status
dop run git-status --params '{"repo":"~/Codes/dop"}'
dop run git-status --params '{"repo":"~/Codes/dop"}' --dry-run

# 查看历史与日志
dop history
dop logs <run-id>

# 启动 Web 控制台（默认 http://127.0.0.1:8765）
dop serve

# 输出或安装内置 Agent SKILL
dop skill
dop skill install
```

## 项目结构

```text
dop/
├── cmd/dop/                 # CLI 主入口
├── internal/
│   ├── cli/                 # Cobra 命令集合 (add/list/show/run/serve/history/logs/skill...)
│   ├── config/              # YAML/JSON 指令仓库与校验器
│   ├── engine/              # 串行执行引擎、Runner 抽象、模板渲染、LogHub
│   ├── model/               # Command / Param / Step / Run 领域模型与 JSON Schema
│   ├── server/              # HTTP REST API、SSE 实时日志流与内嵌前端托管
│   ├── store/               # SQLite (modernc.org/sqlite) 持久化层
│   ├── version/             # 构建版本信息注入
│   └── workspace/           # 工作目录解析与 serve.lock 文件锁
├── skills/dop/SKILL.md      # 内置 Agent Skill 指导文档
├── web/                     # React + TypeScript + Tailwind CSS 前端工程
├── deploy/                  # systemd 与 macOS launchd 服务模板
├── scripts/                 # 跨平台后台服务安装脚本
└── Makefile                 # 构建、测试、安装任务编排
```
