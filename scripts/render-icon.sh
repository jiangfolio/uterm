#!/usr/bin/env bash
# 从终端标识生成应用 PNG，并刷新各平台图标。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# 优先用 PATH 上的 python，确保 GitHub Actions 的 setup-python 能 import Pillow。
if command -v python >/dev/null 2>&1; then
  python "$ROOT/scripts/render-icon.py"
else
  python3 "$ROOT/scripts/render-icon.py"
fi
