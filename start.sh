#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BACKEND_PORT="${PORT:-8000}"
FRONTEND_PORT="${FRONTEND_PORT:-5173}"

require_command() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing required command: $1"
    exit 1
  fi
}

ensure_port_free() {
  if lsof -iTCP:"$1" -sTCP:LISTEN >/dev/null 2>&1; then
    echo "Port $1 is already in use."
    exit 1
  fi
}

cleanup() {
  echo
  echo "Stopping services..."
  kill "${BACKEND_PID:-}" "${FRONTEND_PID:-}" >/dev/null 2>&1 || true
}

trap cleanup INT TERM EXIT

require_command go
require_command npm
ensure_port_free "$BACKEND_PORT"
ensure_port_free "$FRONTEND_PORT"

ensure_frontend_dependencies() {
  if [ ! -d "$ROOT_DIR/frontend/node_modules" ]; then
    echo "Installing frontend dependencies..."
    (cd "$ROOT_DIR/frontend" && npm ci)
  fi

  if ! (cd "$ROOT_DIR/frontend" && node -e "import('rolldown')" >/dev/null 2>&1); then
    echo "Repairing frontend native dependencies for the current Node.js architecture..."
    (cd "$ROOT_DIR/frontend" && npm install)
  fi
}

ensure_frontend_dependencies

echo "=================================="
echo "Starting AI Fund Analysis System"
echo "=================================="

echo ">>> Starting Backend on http://localhost:$BACKEND_PORT"
(cd "$ROOT_DIR/backend" && PORT="$BACKEND_PORT" go run main.go) &
BACKEND_PID=$!

echo ">>> Starting Frontend on http://localhost:$FRONTEND_PORT"
(cd "$ROOT_DIR/frontend" && npm run dev -- --host 127.0.0.1 --port "$FRONTEND_PORT") &
FRONTEND_PID=$!

echo "=================================="
echo "Backend PID: $BACKEND_PID"
echo "Frontend PID: $FRONTEND_PID"
echo "Press Ctrl+C to stop both services."
echo "=================================="

wait "$BACKEND_PID" "$FRONTEND_PID"
