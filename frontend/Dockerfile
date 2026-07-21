# syntax=docker/dockerfile:1

# --- build stage ---------------------------------------------------------
# Use the slim base (same as the backend runtime image) — it has npm and is
# enough for `npm ci` + vite/esbuild, while avoiding a large base-image pull.
FROM node:20-bookworm-slim AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# Build stamp for the sidebar version line (empty in plain local builds).
ARG GIT_COMMIT_TIME
ARG GIT_COMMIT_SHA
ENV VITE_GIT_COMMIT_TIME=$GIT_COMMIT_TIME \
    VITE_GIT_COMMIT_SHA=$GIT_COMMIT_SHA
# VITE_API_BASE_URL defaults to "/api" (relative), so the SPA talks to the
# backend through the nginx /api proxy on the same origin — no rebuild per host.
RUN npm run build

# --- runtime stage -------------------------------------------------------
FROM nginx:1.27-alpine AS runtime
COPY --from=build /app/dist /usr/share/nginx/html
# The server block is bind-mounted from deploy/nginx/conf.d so TLS can be
# enabled later (init-letsencrypt.sh) without rebuilding this image.
EXPOSE 80 443
