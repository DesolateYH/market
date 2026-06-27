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
cd frontend && npx tsc --noEmit && cd ..
```

Abort the deploy if either fails.

### 2. Sync source to the server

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

### 3. Rebuild and roll the stack

Single SSH session (build can take a few minutes). Give Bash a long timeout (~600000ms).

```bash
sleep 3
ssh -i ~/.ssh/id_ed25519 -o StrictHostKeyChecking=no root@example.com \
  'cd /root/market/deploy && docker compose up -d --build 2>&1 | tail -20 && echo "EXIT $?" && docker compose ps'
```

Both `market-backend-1` and `market-web-1` must end up `Up`.

### 4. Verify the live deployment

```bash
unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY   # else WSL proxy 502s the IP
curl -s -o /dev/null -w "GET / -> %{http_code}\n" http://example.com/
sleep 4
ssh -i ~/.ssh/id_ed25519 -o StrictHostKeyChecking=no root@example.com \
  'cd /root/market/deploy && docker compose logs backend --tail 15'
```

Expect `GET / -> 200` and a backend log line `Server is running on :8000`.
Report the HTTP status and container states back to the user.

### 5. Push to origin master

Only after the live deployment is verified healthy, publish the same code to
GitHub. Commit any uncommitted working-tree changes first (the deploy ships the
working tree committed-or-not, but a push needs a commit).

```bash
git add -A && git commit -m "<message>"   # skip if nothing to commit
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
