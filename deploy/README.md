# 部署（Docker Compose）

把前端构建成静态文件交给 nginx 托管，nginx 反代 `/api` 到后端容器；后端编译成静态 Go 二进制（modernc SQLite，纯 Go，无需 CGO）。直接用 IP 经 HTTP 访问，无域名、无 TLS。

## 组件

- `backend` — Go 二进制（镜像内含 node/npx 以便可选的 ACP provider）。监听容器内 `8000`，数据卷 `market-data:/data`（SQLite + reports）。
- `web` — nginx，构建期把前端 `dist` 烤进镜像；监听宿主 `80`，反代 `/api → backend:8000`。

## 首次部署

```bash
cd deploy
cp .env.example .env      # 按需改 ADMIN_PASSWORD / ALLOWED_ORIGINS / 代理
docker compose up -d --build
```

启动后即可经 `http://example.com` 访问（HTTP）。后端首启会按 `.env` 创建 admin；若 `ADMIN_PASSWORD` 留空，密码随机生成并打印一次：

```bash
docker compose logs backend | grep -i admin
```

## 更新版本

```bash
cd deploy
docker compose up -d --build   # 重新构建并滚动重启
```

## ACP provider（claude-code / codex）

镜像把 `@zed-industries/claude-code-acp` 与 `codex-acp` 按 `CommandLine()` 锁定的版本全局装好，后端启动 agent 时优先直接执行全局 bin（`claude-code-acp` / `codex-acp`，见 `resolveAgentCommand`）。不要依赖 `npx -y <pkg>@<ver>`：实测它即使有全局安装也会先向 registry.npmjs.org 拉元数据（镜像里 npm cache 已清空），这个请求走境外代理，代理一抖就把 agent 启动掐死，表现为 `acp prompt: {"code":-32603,...}` / `connection closed`。npx 仅作为全局 bin 不存在时（本地开发）的回退，且 compose 的 `NO_PROXY` 已把 `.npmjs.org` 设为直连。在服务器上跑 ACP 还需要两件事：

1. **agent 登录态**：claude-code-acp 用宿主机的 Claude Code 登录（OAuth 订阅）。compose 已把宿主 `/root/.claude` 和 `/root/.claude.json` 读写挂进容器（路径要与容器内 `HOME=/root` 一致），token 过期可原地刷新。需先在宿主机 `claude /login`。
2. **出网代理**：Anthropic 封锁 CN IP，直连 `api.anthropic.com` 会返回 `403 Request not allowed`（宿主机 `claude` 直连同样如此）。`.env` 里的 `HTTP_PROXY/HTTPS_PROXY=http://host.docker.internal:7890` 让容器经宿主上的 mihomo/clash 代理出网；`extra_hosts: host.docker.internal:host-gateway` 提供该域名解析。代理端口按宿主实际混合端口调整。

OpenAI-compatible provider 不需要上面任何一项，仅需在设置里配 `base_url + api_key + model`（被墙的服务同样靠上面的 `HTTP_PROXY` 出网）。
