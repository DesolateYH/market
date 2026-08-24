#!/usr/bin/env bash
# Publish the market-research reports as a static site on the CN server.
#
# Renders every report under tmp_research_out/ into HTML (backend/tools/publishsite),
# then uploads the result plus the hub page. Idempotent — run it again after each
# new report; the index is rebuilt from whatever is on disk.
#
#   ./scripts/publish-report.sh
#
# Result: http://example.com/reports/  (linked from /hub/)
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SERVER="${MARKET_SERVER:-root@example.com}"
SSH_KEY="${MARKET_SSH_KEY:-$HOME/.ssh/id_ed25519}"
BASE_URL="${MARKET_BASE_URL:-http://example.com}"
REMOTE_STATIC=/root/market/deploy/static

# Call the toolchain by path: a `go` shell function from gvm shadows the binary
# and blows up in a non-interactive shell.
GO_BIN="${MARKET_GO:-$HOME/sdk/go1.24.3/bin/go}"

echo "==> rendering reports"
(cd "$REPO_ROOT/backend" && "$GO_BIN" run ./tools/publishsite \
  -src "$REPO_ROOT/tmp_research_out" \
  -out "$REPO_ROOT/deploy/static/reports")

echo "==> uploading"
# No --delete: the server keeps anything already published even if the local
# tmp_research_out is pruned.
rsync -az -e "ssh -i $SSH_KEY" \
  "$REPO_ROOT/deploy/static/reports/" "$SERVER:$REMOTE_STATIC/reports/"
rsync -az -e "ssh -i $SSH_KEY" \
  "$REPO_ROOT/deploy/static/hub/" "$SERVER:$REMOTE_STATIC/hub/"

echo "==> verifying"
for path in /reports/ /hub/; do
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$BASE_URL$path")
  echo "  $BASE_URL$path -> $code"
  [ "$code" = "200" ] || { echo "FAILED: expected 200"; exit 1; }
done

echo "published: $BASE_URL/reports/"
