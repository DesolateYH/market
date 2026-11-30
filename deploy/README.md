# 部署（Docker Compose）

把前端构建成静态文件交给 nginx 托管，nginx 反代 `/api` 到后端容器；后端编译成静态 Go 二进制（modernc SQLite，纯 Go，无需 CGO）。直接用 IP 经 HTTP 访问，无域名、无 TLS。

## 组件

- `backend` — Go 二进制（镜像内含 node/npx 以便可选的 ACP provider）。监听容器内 `8000`，数据卷 `market-data:/data`（SQLite + reports）。
- `web` — nginx，构建期把前端 `dist` 烤进镜像；监听宿主 `80`，反代 `/api → backend:8000`。

## 静态页面（`deploy/static/`）

`web` 把 `deploy/static/<名字>` 挂到 nginx 根目录下的同名子目录，于是 `http://example.com/<名字>/` 直接可访问——`location /` 的 `try_files $uri $uri/` 会先命中真实目录，再回落到 SPA 的 `index.html`，所以加静态页不需要改 nginx 配置，只加一条 volume。

- `hub/` — 服务总览页（手写，一次性），`/hub/`。列出这台机器上的各个系统，改完重新 `rsync` 即生效。
- `reports/` — 每日市场研判报告，`/reports/`。由 `scripts/publish-report.sh` 从 `tmp_research_out/` 生成后上传，**不进 git**（见 `.gitignore`）。

> 服务器上的 compose 还额外挂了两个只在服务器上存在的静态页：`static/wolf`（狼毛调色器）与 `static/sg-furniture`（家园家具规划器）。它们没有进仓库（页面体积大，且当初的提交被 revert 了），所以**若把仓库里的 compose 整体覆盖到服务器，要把这两条 volume 补回去**。

## 首次部署

```bash
cd deploy
cp .env.example .env      # 必填 ADMIN_PASSPHRASE（空库时不填会拒绝启动）；按需改 ALLOWED_ORIGINS / 代理
docker compose up -d --build
```

启动后即可经 `http://example.com` 访问（HTTP）。后端首启会按 `.env` 里的 `ADMIN_PASSPHRASE` 创建 admin，**口令不会出现在日志里**（日志里只会说「已按 ADMIN_PASSPHRASE 创建管理员账号」）：

```bash
docker compose logs backend | grep -i admin
```

## 更新版本

```bash
cd deploy
docker compose up -d --build   # 重新构建并滚动重启
```

## ACP provider（claude-code / codex）

镜像把 `@agentclientprotocol/claude-agent-acp` 与 `codex-acp` 按 `CommandLine()` 锁定的版本全局装好，后端启动 agent 时优先直接执行全局 bin（`claude-agent-acp` / `codex-acp`，见 `resolveAgentCommand`）。不要依赖 `npx -y <pkg>@<ver>`：实测它即使有全局安装也会先向 registry.npmjs.org 拉元数据（镜像里 npm cache 已清空），这个请求走境外代理，代理一抖就把 agent 启动掐死，表现为 `acp prompt: {"code":-32603,...}` / `connection closed`。npx 仅作为全局 bin 不存在时（本地开发）的回退，且 compose 的 `NO_PROXY` 已把 `.npmjs.org` 设为直连。在服务器上跑 ACP 还需要两件事：

1. **agent 登录态**：claude-agent-acp 用宿主机的 Claude Code 登录（OAuth 订阅）。compose 已把宿主 `/root/.claude` 和 `/root/.claude.json` 读写挂进容器（路径要与容器内 `HOME=/root` 一致），token 过期可原地刷新。需先在宿主机 `claude /login`。
2. **出网代理**：Anthropic 封锁 CN IP，直连 `api.anthropic.com` 会返回 `403 Request not allowed`（宿主机 `claude` 直连同样如此）。`.env` 里的 `HTTP_PROXY/HTTPS_PROXY=http://host.docker.internal:7890` 让容器经宿主上的 mihomo/clash 代理出网；`extra_hosts: host.docker.internal:host-gateway` 提供该域名解析。代理端口按宿主实际混合端口调整。

**opencode**：镜像另装了 `@opencode/cli@2.4.2`，设置里选 OpenCode 时后端启动 `opencode acp`。它用宿主机的 opencode 登录：compose 把宿主 `/root/.config/opencode` 和 `/root/.local/share/opencode` 读写挂进容器，需先在宿主机 `opencode auth login`。opencode 的状态存在这个目录的 SQLite 里，宿主机和镜像的 opencode 要是同一个版本。

OpenAI-compatible provider 不需要上面任何一项，仅需在设置里配 `base_url + api_key + model`（被墙的服务同样靠上面的 `HTTP_PROXY` 出网）。
