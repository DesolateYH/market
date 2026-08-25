#!/usr/bin/env bash
# Cut and publish a new Android shell release for the self-hosted auto-update.
#
# Bumps versionCode, builds a release APK (debug-signed on purpose — see
# app/build.gradle), writes the version.json manifest the frontend polls, and
# uploads both to the server's /app/ static dir.
#
#   ./mobile/release.sh [versionName] [notes]     # bump + build + upload
#   ./mobile/release.sh --no-upload               # bump + build only
#
# versionName defaults to the one already in build.gradle; notes default to
# "壳更新". Result: http://example.com/app/version.json
set -euo pipefail

MOBILE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$MOBILE_DIR/.." && pwd)"
SERVER="${MARKET_SERVER:-root@example.com}"
SSH_KEY="${MARKET_SSH_KEY:-$HOME/.ssh/id_ed25519}"
BASE_URL="${MARKET_BASE_URL:-http://example.com}"
REMOTE_APP=/root/market/deploy/static/app
GRADLE_FILE="$MOBILE_DIR/android/app/build.gradle"
OUT_DIR="$REPO_ROOT/deploy/static/app"

UPLOAD=1
if [ "${1:-}" = "--no-upload" ]; then
  UPLOAD=0
  shift
fi
VERSION_NAME="${1:-}"
NOTES="${2:-壳更新}"

# JDK/SDK paths live in env.sh; gradle won't find them in a non-interactive shell.
source "$MOBILE_DIR/env.sh"

echo "==> bumping versionCode"
CURRENT_CODE=$(sed -n 's/^[[:space:]]*versionCode \([0-9]*\)$/\1/p' "$GRADLE_FILE")
[ -n "$CURRENT_CODE" ] || { echo "FAILED: versionCode not found in $GRADLE_FILE"; exit 1; }
NEXT_CODE=$((CURRENT_CODE + 1))
sed -i '' "s/^\([[:space:]]*\)versionCode $CURRENT_CODE\$/\1versionCode $NEXT_CODE/" "$GRADLE_FILE"
if [ -n "$VERSION_NAME" ]; then
  sed -i '' "s/^\([[:space:]]*\)versionName \".*\"\$/\1versionName \"$VERSION_NAME\"/" "$GRADLE_FILE"
else
  VERSION_NAME=$(sed -n 's/^[[:space:]]*versionName "\(.*\)"$/\1/p' "$GRADLE_FILE")
fi
echo "  versionCode $CURRENT_CODE -> $NEXT_CODE, versionName $VERSION_NAME"

echo "==> building"
(cd "$MOBILE_DIR/android" && ./gradlew --quiet assembleRelease)
APK="$MOBILE_DIR/android/app/build/outputs/apk/release/app-release.apk"
[ -f "$APK" ] || { echo "FAILED: no APK at $APK"; exit 1; }

echo "==> writing manifest"
mkdir -p "$OUT_DIR"
cp "$APK" "$OUT_DIR/market.apk"
SHA256=$(shasum -a 256 "$OUT_DIR/market.apk" | cut -d' ' -f1)
# NOTES goes through python for JSON escaping — release notes are free text.
python3 - "$NEXT_CODE" "$VERSION_NAME" "$SHA256" "$NOTES" > "$OUT_DIR/version.json" <<'EOF'
import json, sys
code, name, sha, notes = sys.argv[1:5]
print(json.dumps({
    "versionCode": int(code),
    "versionName": name,
    "apkUrl": "/app/market.apk",
    "sha256": sha,
    "notes": notes,
}, ensure_ascii=False, indent=2))
EOF
cat "$OUT_DIR/version.json"

if [ "$UPLOAD" = "0" ]; then
  echo "built (not uploaded): $OUT_DIR/market.apk"
  exit 0
fi

echo "==> uploading"
# APK first, manifest second: a client that reads the new manifest mid-upload
# must find the matching APK already in place.
rsync -az -e "ssh -i $SSH_KEY" "$OUT_DIR/market.apk" "$SERVER:$REMOTE_APP/market.apk"
rsync -az -e "ssh -i $SSH_KEY" "$OUT_DIR/version.json" "$SERVER:$REMOTE_APP/version.json"

echo "==> verifying"
for path in /app/version.json /app/market.apk; do
  code=$(curl -s -o /dev/null -w '%{http_code}' --max-time 10 "$BASE_URL$path")
  echo "  $BASE_URL$path -> $code"
  [ "$code" = "200" ] || { echo "FAILED: expected 200 (是不是还没在服务器 compose 里挂载 /app？见 deploy/docker-compose.yml)"; exit 1; }
done

echo "published: versionCode $NEXT_CODE ($VERSION_NAME)"
