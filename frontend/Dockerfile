# syntax=docker/dockerfile:1

# --- build stage ---------------------------------------------------------
# Use the slim base (same as the backend runtime image) — it has npm and is
# enough for `npm ci` + vite/esbuild, while avoiding a large base-image pull.
FROM node:20-bookworm-slim AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
# VITE_API_BASE_URL defaults to "/api" (relative), so the SPA talks to the
# backend through the nginx /api proxy on the same origin — no rebuild per host.
RUN npm run build

# --- runtime stage -------------------------------------------------------
FROM nginx:1.27-alpine AS runtime
COPY --from=build /app/dist /usr/share/nginx/html
# The server block is bind-mounted from deploy/nginx/conf.d so TLS can be
# enabled later (init-letsencrypt.sh) without rebuilding this image.
EXPOSE 80 443
