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

# --- Proxy auto-injection for the backend ----------------------------------
# Upstream AI providers (OpenRouter -> OpenAI) are region-blocked from CN, so
# the backend must egress through a proxy. Go's net/http only honors the
# HTTP(S)_PROXY env vars (NOT the system proxy), and it reads them once at
# process start -- so we resolve the proxy here, before launching the backend.
#   - If you already exported HTTPS_PROXY (e.g. via a `proxy` helper), we reuse it.
#   - On macOS we probe a local proxy (ClashX/Surge etc.) at 127.0.0.1.
#   - On Linux/WSL2 we probe the default gateway (the Windows host under WSL2).
#   - Port defaults to 7890; override by exporting PROXY_PORT.
# Detection must never abort the script: every probe degrades to a warning.
probe_tcp() {
  if command -v timeout >/dev/null 2>&1; then
    timeout 2 bash -c "</dev/tcp/$1/$2" >/dev/null 2>&1
  else
    bash -c "</dev/tcp/$1/$2" >/dev/null 2>&1
  fi
}

PROXY_PORT="${PROXY_PORT:-7890}"
BACKEND_PROXY="${HTTPS_PROXY:-${https_proxy:-}}"
if [ -n "$BACKEND_PROXY" ]; then
  echo ">>> Using existing proxy for backend: $BACKEND_PROXY"
else
  if [ "$(uname -s)" = "Darwin" ]; then
    PROXY_HOST="127.0.0.1"
  else
    PROXY_HOST="$(ip route show default 2>/dev/null | awk '/default/ {print $3; exit}' || true)"
  fi
  if [ -n "$PROXY_HOST" ] && probe_tcp "$PROXY_HOST" "$PROXY_PORT"; then
    BACKEND_PROXY="http://$PROXY_HOST:$PROXY_PORT"
    echo ">>> Auto-detected proxy at $BACKEND_PROXY (enabled for backend)"
  else
    echo ">>> WARNING: no proxy set and none reachable at ${PROXY_HOST:-gateway}:$PROXY_PORT."
    echo "    Backend will connect directly; AI calls may return 403 'not available in your region'."
    echo "    Start your proxy (or export HTTPS_PROXY / PROXY_PORT) and re-run."
  fi
fi

echo "=================================="
echo "Starting AI Fund Analysis System"
echo "=================================="

echo ">>> Starting Backend on http://localhost:$BACKEND_PORT"
(cd "$ROOT_DIR/backend" \
  && PORT="$BACKEND_PORT" \
     HTTP_PROXY="$BACKEND_PROXY" HTTPS_PROXY="$BACKEND_PROXY" \
     NO_PROXY="localhost,127.0.0.1" no_proxy="localhost,127.0.0.1" \
     go run main.go) &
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
