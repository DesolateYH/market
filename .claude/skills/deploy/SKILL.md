---
name: deploy
description: Use when the user asks to deploy the market app, ship/push current changes to production, or "部署到线上" — syncs the working tree to the CN server, rebuilds the Docker Compose stack, and pushes to origin master.
---

# Deploy market to production

Deploys the **current local working tree** (committed or not) of this repo to the
production server and rolls the Docker Compose stack.

## Facts

- Server: `root@example.com` (Tencent Cloud, CN IP), SSH key `~/.ssh/id_ed25519`, no passphrase.
- Remote app dir: `/root/market` — **not a git checkout**, plain uploaded files. Compose lives in `/root/market/deploy`.
- Access is plain **HTTP on the bare IP**: `http://example.com` (no domain, no TLS).
- Images build **from source inside Docker** (multi-stage). The server needs only the
  source tree — `node_modules`/`dist` are built in-image, so they are excluded from the sync.
- `gotcha` sshd rate-limits rapid reconnects. Space SSH commands a few seconds apart; do not hammer.

## Do NOT touch

- `/root/market/deploy/.env` — holds real admin password + proxy config. The sync below
  never writes into `deploy/`, so it is safe. Never run `rsync --delete` or overwrite it.
- The host `/root/.claude` + `/root/.claude.json` mounts (ACP login state).

## Procedure

Run from the repo root (`/mnt/c/Users/DesolateYH/GolandProjects/market`).

### 1. (Recommended) Verify locally before shipping

```bash
cd backend && go build ./... && go test ./... ; cd ..
cd frontend && npx tsc -b && npm run lint && ./node_modules/.bin/vitest run --maxWorkers=3 ; cd ..
```

Abort the deploy if any of them fails.

`--maxWorkers=3`: at full parallelism this box saturates and ~10 of the
`userEvent`-driven page tests (each 0.8–1.3s on its own) blow their timeout.
They pass individually and they pass at 3 workers — a red run at full
parallelism is almost always this, so re-check before believing it.

Invoke vitest through `./node_modules/.bin/`, not `npx`: npx sometimes resolves
a stale copy from its own cache and dies with `ERR_MODULE_NOT_FOUND` on a
vitest chunk.

`tsc -b`, **not** `tsc --noEmit`: the root `tsconfig.json` is `{"files": [], "references": [...]}`,
so `--noEmit` type-checks zero files and exits 0 no matter what is broken. It
passed clean on a tree with four `TS2451 Cannot redeclare block-scoped variable`
errors in it.

### 2. Commit before shipping

The web image is stamped with HEAD's commit time + sha (sidebar「版本」line), so
the working tree must be committed BEFORE the deploy or the stamp lies about
what's live. Push still waits until step 6.

```bash
git add -A && git commit -m "<message>"   # skip if nothing to commit
```

### 3. Sync source to the server

`tar`-stream over SSH (local WSL has no `rsync`). Only `backend/` and `frontend/`
change in normal work; include `deploy/` only when compose/nginx changed (it will
not clobber `.env`, which is not in the repo).

```bash
cd /mnt/c/Users/DesolateYH/GolandProjects/market
tar czf - \
  --exclude='node_modules' \
  --exclude='.git' \
  --exclude='dist' \
  --exclude='*.db' \
  backend frontend \
| ssh -i ~/.ssh/id_ed25519 -o StrictHostKeyChecking=no root@example.com \
    'tar xzf - -C /root/market && echo SYNC_OK'
```

Confirm `SYNC_OK` printed.

### 4. Rebuild and roll the stack

Single SSH session (build can take a few minutes). Give Bash a long timeout (~600000ms).
`GIT_COMMIT_TIME`/`GIT_COMMIT_SHA` feed the web image's build args (compose
interpolates them from the remote shell env); the server has no `.git`, so they
must be computed locally and inlined into the SSH command.

```bash
sleep 3
GIT_COMMIT_TIME=$(git log -1 --format=%cI)
GIT_COMMIT_SHA=$(git rev-parse HEAD)
ssh -i ~/.ssh/id_ed25519 -o StrictHostKeyChecking=no root@example.com \
  "cd /root/market/deploy && GIT_COMMIT_TIME='$GIT_COMMIT_TIME' GIT_COMMIT_SHA='$GIT_COMMIT_SHA' docker compose up -d --build 2>&1 | tail -20 && echo \"EXIT \$?\" && docker compose ps"
```

Both `market-backend-1` and `market-web-1` must end up `Up`.

### 5. Verify the live deployment

```bash
unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY   # else WSL proxy 502s the IP
curl -s -o /dev/null -w "GET / -> %{http_code}\n" http://example.com/
sleep 4
ssh -i ~/.ssh/id_ed25519 -o StrictHostKeyChecking=no root@example.com \
  'cd /root/market/deploy && docker compose logs backend --tail 15'
```

Expect `GET / -> 200` and a backend log line `Server is running on :8000`.
Report the HTTP status and container states back to the user.

### 6. Push to origin master

Only after the live deployment is verified healthy, publish the same code
(already committed in step 2) to GitHub.

```bash
# GitHub is foreign and CN-blocked: route the push THROUGH the host proxy.
# (Unlike the live-IP curl in step 4, do NOT unset the proxy here.)
https_proxy=http://172.24.64.1:7890 http_proxy=http://172.24.64.1:7890 \
  git push origin master 2>&1 | tail -8
```

Confirm the `... -> master` ref-update line printed. The push occasionally fails
once with a TLS handshake error; just retry the same command.

## Notes

- The build pulls Go modules and runs `npm` inside Docker — needs egress, which has
  worked from this server. If a build fails on network, check the host mihomo proxy
  (`:7890`, control API `:9090`) per the server-proxy notes.
- New files and edits are picked up by the tar sync; **file deletions are not** (tar
  extract won't remove server-side files). If you deleted source files, also `rm` them
  on the server before rebuilding.
- ACP claude-code provider additionally needs the host proxy + mounted Claude login;
  unrelated to a normal code deploy.
