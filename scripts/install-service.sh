#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

ACTION="install"
DOP_BIN="${DOP_BIN:-${HOME}/.local/bin/dop}"
DOP_HOME="${DOP_HOME:-${HOME}/.local/dop}"
DOP_HOST="${DOP_HOST:-127.0.0.1}"
DOP_PORT="${DOP_PORT:-8765}"
DOP_AUTH_TOKEN="${DOP_AUTH_TOKEN:-}"
DOP_PATH="${DOP_PATH:-/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin:${HOME}/.local/bin}"

usage() {
  cat <<EOF
Usage: $(basename "$0") [install|uninstall] [options]

Options:
  --bin PATH        Path to dop binary (default: ${DOP_BIN})
  --home PATH       dop workspace directory (default: ${DOP_HOME})
  --host HOST       Bind host (default: ${DOP_HOST})
  --port PORT       Bind port (default: ${DOP_PORT})
  --token TOKEN     Optional Bearer auth token
  -h, --help        Show this help
EOF
}

if [[ $# -gt 0 ]]; then
  case "$1" in
    install|uninstall)
      ACTION="$1"
      shift
      ;;
  esac
fi

while [[ $# -gt 0 ]]; do
  case "$1" in
    --bin) DOP_BIN="$2"; shift 2 ;;
    --home) DOP_HOME="$2"; shift 2 ;;
    --host) DOP_HOST="$2"; shift 2 ;;
    --port) DOP_PORT="$2"; shift 2 ;;
    --token) DOP_AUTH_TOKEN="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage; exit 1 ;;
  esac
done

escape_sed() {
  printf '%s' "$1" | sed -e 's/[&|\\]/\\&/g'
}

render_template() {
  local src="$1"
  local dst="$2"
  local log_dir="${DOP_HOME}/logs"
  mkdir -p "$(dirname "$dst")" "${log_dir}"

  sed \
    -e "s|{{DOP_BIN}}|$(escape_sed "${DOP_BIN}")|g" \
    -e "s|{{DOP_HOME}}|$(escape_sed "${DOP_HOME}")|g" \
    -e "s|{{DOP_HOST}}|$(escape_sed "${DOP_HOST}")|g" \
    -e "s|{{DOP_PORT}}|$(escape_sed "${DOP_PORT}")|g" \
    -e "s|{{DOP_AUTH_TOKEN}}|$(escape_sed "${DOP_AUTH_TOKEN}")|g" \
    -e "s|{{DOP_PATH}}|$(escape_sed "${DOP_PATH}")|g" \
    -e "s|{{DOP_LOG_DIR}}|$(escape_sed "${log_dir}")|g" \
    "$src" > "$dst"
}

OS="$(uname -s)"

case "${OS}" in
  Darwin)
    PLIST_DST="${HOME}/Library/LaunchAgents/com.dop.serve.plist"
    DOMAIN="gui/$(id -u)"
    if [[ "${ACTION}" == "uninstall" ]]; then
      launchctl bootout "${DOMAIN}" "${PLIST_DST}" >/dev/null 2>&1 || true
      rm -f "${PLIST_DST}"
      echo "Uninstalled macOS LaunchAgent: ${PLIST_DST}"
      exit 0
    fi

    if [[ ! -x "${DOP_BIN}" ]]; then
      echo "Error: dop binary not found or not executable at ${DOP_BIN}" >&2
      exit 1
    fi

    mkdir -p "${DOP_HOME}/commands" "${DOP_HOME}/logs"
    launchctl bootout "${DOMAIN}" "${PLIST_DST}" >/dev/null 2>&1 || true
    render_template "${ROOT_DIR}/deploy/launchd/com.dop.serve.plist" "${PLIST_DST}"
    launchctl bootstrap "${DOMAIN}" "${PLIST_DST}"
    launchctl kickstart -k "${DOMAIN}/com.dop.serve" >/dev/null 2>&1 || true

    echo "Installed and started macOS LaunchAgent: ${PLIST_DST}"
    echo "Web UI: http://${DOP_HOST}:${DOP_PORT}"
    echo "Logs:   ${DOP_HOME}/logs/serve.stdout.log"
    ;;

  Linux)
    UNIT_DIR="${HOME}/.config/systemd/user"
    UNIT_DST="${UNIT_DIR}/dop.service"
    if [[ "${ACTION}" == "uninstall" ]]; then
      systemctl --user disable --now dop.service >/dev/null 2>&1 || true
      rm -f "${UNIT_DST}"
      systemctl --user daemon-reload >/dev/null 2>&1 || true
      echo "Uninstalled systemd user service: ${UNIT_DST}"
      exit 0
    fi

    if [[ ! -x "${DOP_BIN}" ]]; then
      echo "Error: dop binary not found or not executable at ${DOP_BIN}" >&2
      exit 1
    fi

    mkdir -p "${DOP_HOME}/commands"
    render_template "${ROOT_DIR}/deploy/systemd/dop.service" "${UNIT_DST}"
    systemctl --user daemon-reload
    systemctl --user enable --now dop.service

    echo "Installed and started systemd user service: ${UNIT_DST}"
    echo "Web UI: http://${DOP_HOST}:${DOP_PORT}"
    echo "Status: systemctl --user status dop.service"
    ;;

  *)
    echo "Unsupported OS for automatic service installation: ${OS}" >&2
    echo "Templates are available under ${ROOT_DIR}/deploy/" >&2
    exit 1
    ;;
esac
