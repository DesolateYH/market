# 部署（Docker Compose）

把前端构建成静态文件交给 nginx 托管，nginx 反代 `/api` 到后端容器；后端编译成静态 Go 二进制（modernc SQLite，纯 Go，无需 CGO）。证书用 Let's Encrypt（webroot 挑战）。

## 组件

- `backend` — Go 二进制（镜像内含 node/npx 以便可选的 ACP provider）。监听容器内 `8000`，数据卷 `market-data:/data`（SQLite + reports）。
- `web` — nginx，构建期把前端 `dist` 烤进镜像；监听宿主 `80/443`，反代 `/api → backend:8000`。
- `certbot` — 每 12h 续期；首次签发由 `init-letsencrypt.sh` 触发。

## 首次部署

```bash
cd deploy
cp .env.example .env      # 按需改 ADMIN_PASSWORD / ALLOWED_ORIGINS / 代理
docker compose up -d --build
```

启动后即可经 `http://120.48.178.102` 访问（HTTP）。后端首启会按 `.env` 创建 admin；若 `ADMIN_PASSWORD` 留空，密码随机生成并打印一次：

```bash
docker compose logs backend | grep -i admin
```

## 启用 HTTPS

先把 DNS A 记录指到本机：

```
market.chinaqwe.top  A  120.48.178.102
```

解析生效后，一次性签发并切到 HTTPS：

```bash
cd deploy
./init-letsencrypt.sh          # 失败可加 STAGING=1 先验证流程
```

完成后 `https://market.chinaqwe.top` 生效，HTTP 自动 301 跳转。

## 更新版本

```bash
cd deploy
docker compose up -d --build   # 重新构建并滚动重启
```

## ACP provider 注意事项

镜像里带了 node/npx，但在无头容器里跑 ACP（Codex / Claude Code）有现实限制：需要 agent 的登录态（如 `claude /login`）、能访问 npm registry、CN 环境可能要走代理。服务器上**推荐用 OpenAI-compatible provider**；ACP 留作本地使用。
