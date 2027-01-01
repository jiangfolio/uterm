#!/usr/bin/env bash
# 交叉编译采集 Agent，供桌面端嵌入并安装到远端 Linux。
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/internal/monitor/agents"
mkdir -p "$OUT"
cd "$ROOT"
export CGO_ENABLED=0
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$OUT/uterm-agent-linux-amd64" ./cmd/uterm-agent
GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$OUT/uterm-agent-linux-arm64" ./cmd/uterm-agent
chmod 755 "$OUT/uterm-agent-linux-amd64" "$OUT/uterm-agent-linux-arm64"
