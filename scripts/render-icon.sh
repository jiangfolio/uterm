#!/usr/bin/env bash
# 从终端标识生成应用 PNG，并刷新各平台图标。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
if command -v python3 >/dev/null 2>&1; then
  python3 "$ROOT/scripts/render-icon.py"
else
  python "$ROOT/scripts/render-icon.py"
fi
