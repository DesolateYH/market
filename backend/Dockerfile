# syntax=docker/dockerfile:1

# --- build stage ---------------------------------------------------------
FROM golang:1.25-bookworm AS build
# Use a China-friendly module mirror; proxy.golang.org is slow/unreachable from CN.
ENV GOPROXY=https://goproxy.cn,direct
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# modernc.org/sqlite is pure Go, so we build a static binary (no CGO).
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/market-backend .

# --- runtime stage -------------------------------------------------------
# node/npx is kept so the optional ACP provider (codex-acp / claude-agent-acp,
# launched via `npx -y ...`) can run. The OpenAI-compatible provider needs none
# of it. See deploy/README.md for the ACP-in-container caveats (agent auth, npm
# registry access).
FROM node:20-bookworm-slim AS runtime
WORKDIR /app
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates tzdata \
    && rm -rf /var/lib/apt/lists/*
# Bake the ACP agents into the image at the exact versions CommandLine() pins, so
# `npx -y <pkg>@<ver>` resolves the pre-installed global instantly (no runtime
# registry fetch, no per-call npx cache that can corrupt and break launches).
RUN npm install -g \
    @agentclientprotocol/claude-agent-acp@0.70.0 \
    @zed-industries/codex-acp@0.16.0 \
    && npm cache clean --force
# opencode is its own ACP agent (`opencode acp`). npm pulls all four linux-x64
# platform packages (~275MB each; `--omit=optional` did not stop it in this
# image's npm on 2026-12-01 and the layer came out 1.4GB too large). The
# postinstall hard-links the one this CPU needs to bin/opencode.exe, so the
# rest can go in the same layer. `opencode --version` fails the build if that
# left nothing runnable.
RUN npm install -g @opencode/cli@2.4.2 \
    && rm -rf "$(npm root -g)/@opencode/cli/node_modules" \
    && npm cache clean --force \
    && opencode --version
COPY --from=build /out/market-backend /app/market-backend
ENV PORT=8000 \
    DB_PATH=/data/app.db \
    REPORTS_DIR=/data/reports \
    GIN_MODE=release
VOLUME ["/data"]
EXPOSE 8000
ENTRYPOINT ["/app/market-backend"]
