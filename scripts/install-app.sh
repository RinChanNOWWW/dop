#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

ACTION="install"
DOP_URL="${DOP_URL:-http://127.0.0.1:8765}"
APP_DIR="${APP_DIR:-${HOME}/Applications}"
APP_NAME="dop"

usage() {
  cat <<EOF
Usage: $(basename "$0") [install|uninstall] [options]

Creates a clickable desktop application shortcut for the dop Web UI
(macOS ~/Applications/dop.app or Linux ~/.local/share/applications/dop.desktop).

Options:
  --url URL         dop Web UI URL (default: ${DOP_URL})
  --dir PATH        Install directory on macOS (default: ${APP_DIR})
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
    --url) DOP_URL="$2"; shift 2 ;;
    --dir) APP_DIR="$2"; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage; exit 1 ;;
  esac
done

generate_macos_icns() {
  local svg_path="$1"
  local icns_out="$2"
  local tmp_dir
  tmp_dir="$(mktemp -d)"
  trap 'rm -rf "${tmp_dir}"' RETURN

  local base_png="${tmp_dir}/base.png"

  # Prefer macOS qlmanage to rasterize the vector SVG crisply at 1024x1024.
  if command -v qlmanage >/dev/null 2>&1 && [[ -f "${svg_path}" ]]; then
    qlmanage -t -s 1024 -o "${tmp_dir}" "${svg_path}" >/dev/null 2>&1 || true
    local rendered="${tmp_dir}/$(basename "${svg_path}").png"
    if [[ -f "${rendered}" ]]; then
      cp "${rendered}" "${base_png}"
    fi
  fi

  # Fallback: generate a clean 512x512 indigo rounded-square lightning PNG via python3 stdlib.
  if [[ ! -f "${base_png}" ]] && command -v python3 >/dev/null 2>&1; then
    python3 - "${base_png}" <<'PYEOF'
import math, struct, sys, zlib

w = h = 512
radius = 112.0

def in_rounded_rect(x, y):
    cx = min(max(x, radius), w - 1 - radius)
    cy = min(max(y, radius), h - 1 - radius)
    return (x - cx) ** 2 + (y - cy) ** 2 <= radius ** 2

# Lightning polygon matching icon.svg
poly = [(294, 92), (144, 282), (250, 282), (218, 420), (368, 230), (262, 230)]

def in_poly(x, y):
    inside = False
    n = len(poly)
    j = n - 1
    for i in range(n):
        xi, yi = poly[i]
        xj, yj = poly[j]
        if ((yi > y) != (yj > y)) and (x < (xj - xi) * (y - yi) / (yj - yi + 1e-9) + xi):
            inside = not inside
        j = i
    return inside

rows = []
for y in range(h):
    row = bytearray([0])
    t = y / (h - 1)
    r_bg = int(99 + (67 - 99) * t)
    g_bg = int(102 + (56 - 102) * t)
    b_bg = int(241 + (202 - 241) * t)
    for x in range(w):
        if not in_rounded_rect(x, y):
            row.extend((0, 0, 0, 0))
        elif in_poly(x, y):
            row.extend((255, 255, 255, 255))
        else:
            row.extend((r_bg, g_bg, b_bg, 255))
    rows.append(bytes(row))

raw = b"".join(rows)
def chunk(tag, data):
    return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", zlib.crc32(tag + data) & 0xffffffff)

png = b"\x89PNG\r\n\x1a\n"
png += chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0))
png += chunk(b"IDAT", zlib.compress(raw, 6))
png += chunk(b"IEND", b"")
with open(sys.argv[1], "wb") as f:
    f.write(png)
PYEOF
  fi

  if [[ -f "${base_png}" ]] && command -v sips >/dev/null 2>&1 && command -v iconutil >/dev/null 2>&1; then
    local iconset="${tmp_dir}/AppIcon.iconset"
    mkdir -p "${iconset}"
    for sz in 16 32 128 256 512; do
      sips -z "${sz}" "${sz}" "${base_png}" --out "${iconset}/icon_${sz}x${sz}.png" >/dev/null 2>&1
      local sz2=$((sz * 2))
      sips -z "${sz2}" "${sz2}" "${base_png}" --out "${iconset}/icon_${sz}x${sz}@2x.png" >/dev/null 2>&1
    done
    iconutil -c icns "${iconset}" -o "${icns_out}" >/dev/null 2>&1 || true
  fi
}

OS="$(uname -s)"

case "${OS}" in
  Darwin)
    APP_BUNDLE="${APP_DIR}/${APP_NAME}.app"
    if [[ "${ACTION}" == "uninstall" ]]; then
      rm -rf "${APP_BUNDLE}"
      echo "Removed macOS app shortcut: ${APP_BUNDLE}"
      exit 0
    fi

    mkdir -p "${APP_BUNDLE}/Contents/MacOS" "${APP_BUNDLE}/Contents/Resources"

    cat > "${APP_BUNDLE}/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>dop</string>
  <key>CFBundleDisplayName</key>
  <string>dop</string>
  <key>CFBundleIdentifier</key>
  <string>com.dop.launcher</string>
  <key>CFBundleVersion</key>
  <string>0.1.1</string>
  <key>CFBundleShortVersionString</key>
  <string>0.1.1</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleExecutable</key>
  <string>dop-launcher</string>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>LSUIElement</key>
  <true/>
  <key>NSHighResolutionCapable</key>
  <true/>
</dict>
</plist>
EOF

    cat > "${APP_BUNDLE}/Contents/MacOS/dop-launcher" <<EOF
#!/usr/bin/env bash
set -euo pipefail

URL="${DOP_URL}"

# Auto-kickstart LaunchAgent if dop serve isn't up yet.
if ! /usr/bin/curl -fsS --max-time 1 "\${URL}/api/health" >/dev/null 2>&1; then
  /bin/launchctl kickstart "gui/\$(id -u)/com.dop.serve" >/dev/null 2>&1 || true
  for _ in 1 2 3 4 5; do
    if /usr/bin/curl -fsS --max-time 1 "\${URL}/api/health" >/dev/null 2>&1; then
      break
    fi
    sleep 0.3
  done
fi

# Open in standalone app window mode using an installed Chromium-based browser if available.
for browser in \
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
  "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge" \
  "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser" \
  "/Applications/Chromium.app/Contents/MacOS/Chromium"
do
  if [[ -x "\${browser}" ]]; then
    nohup "\${browser}" --app="\${URL}" >/dev/null 2>&1 &
    exit 0
  fi
done

# Fallback to system default browser.
/usr/bin/open "\${URL}"
EOF
    chmod +x "${APP_BUNDLE}/Contents/MacOS/dop-launcher"

    generate_macos_icns "${ROOT_DIR}/web/public/icon.svg" "${APP_BUNDLE}/Contents/Resources/AppIcon.icns"

    # Refresh Finder / Spotlight icon cache.
    touch "${APP_BUNDLE}"
    echo "Installed macOS app shortcut: ${APP_BUNDLE}"
    echo "You can launch it via Spotlight (dop), Finder (~/Applications/dop.app), or drag it to the Dock."
    ;;

  Linux)
    DESKTOP_DIR="${HOME}/.local/share/applications"
    DESKTOP_FILE="${DESKTOP_DIR}/dop.desktop"
    ICON_DIR="${HOME}/.local/share/icons/hicolor/scalable/apps"
    if [[ "${ACTION}" == "uninstall" ]]; then
      rm -f "${DESKTOP_FILE}" "${ICON_DIR}/dop.svg"
      echo "Removed Linux desktop shortcut: ${DESKTOP_FILE}"
      exit 0
    fi

    mkdir -p "${DESKTOP_DIR}" "${ICON_DIR}"
    cp "${ROOT_DIR}/web/public/icon.svg" "${ICON_DIR}/dop.svg"

    EXEC_CMD="xdg-open ${DOP_URL}"
    for browser in google-chrome chromium chromium-browser microsoft-edge brave-browser; do
      if command -v "${browser}" >/dev/null 2>&1; then
        EXEC_CMD="${browser} --app=${DOP_URL}"
        break
      fi
    done

    cat > "${DESKTOP_FILE}" <<EOF
[Desktop Entry]
Name=dop
Comment=Shortcut Command Automation Engine
Exec=${EXEC_CMD}
Icon=dop
Terminal=false
Type=Application
Categories=Development;Utility;
EOF
    chmod +x "${DESKTOP_FILE}"
    echo "Installed Linux desktop shortcut: ${DESKTOP_FILE}"
    ;;

  *)
    echo "Unsupported OS: ${OS}" >&2
    exit 1
    ;;
esac
