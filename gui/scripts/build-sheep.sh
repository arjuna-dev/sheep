#!/usr/bin/env bash
set -euo pipefail

GUI_DIR="$(cd "$(dirname "$0")/.." && pwd)"
SHEEP_ROOT="$(cd "$GUI_DIR/.." && pwd)"
mkdir -p "$GUI_DIR/bin"
cd "$SHEEP_ROOT"
go build -o "$GUI_DIR/bin/sheep" ./cmd/sheep
chmod 755 "$GUI_DIR/bin/sheep"
