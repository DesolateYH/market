#!/usr/bin/env bash
# One-time TLS bootstrap. Run on the server, from the deploy/ directory, AFTER
# the domain's A record points at this host:
#
#     market.chinaqwe.top  A  120.48.178.102
#
# It obtains a Let's Encrypt cert via the webroot challenge, then swaps nginx to
# the HTTPS config and reloads. Safe to re-run (certbot will keep the cert).
set -euo pipefail

DOMAIN="${DOMAIN:-market.chinaqwe.top}"
EMAIL="${EMAIL:-ws.qiu@aftership.com}"
STAGING="${STAGING:-0}" # set STAGING=1 to test against Let's Encrypt staging

cd "$(dirname "$0")"

echo ">>> Checking $DOMAIN resolves to this server…"
resolved="$(getent hosts "$DOMAIN" | awk '{print $1}' | head -1 || true)"
if [ -z "$resolved" ]; then
  echo "!!! $DOMAIN does not resolve yet. Add the A record and retry." >&2
  exit 1
fi
echo "    $DOMAIN -> $resolved"

echo ">>> Ensuring web (nginx) is up for the ACME challenge…"
docker compose up -d web

staging_flag=""
[ "$STAGING" = "1" ] && staging_flag="--staging"

echo ">>> Requesting certificate for $DOMAIN…"
# --entrypoint certbot is required: the compose service's entrypoint is the
# 12h renew loop, so a plain `run certbot certonly …` would run that loop
# (and sleep) instead of issuing the cert.
docker compose run --rm --entrypoint certbot certbot certonly --webroot -w /var/www/certbot \
  $staging_flag --email "$EMAIL" --agree-tos --no-eff-email -d "$DOMAIN"

echo ">>> Writing HTTPS nginx config…"
cat > nginx/conf.d/market.conf <<NGINX
server {
    listen 80;
    listen [::]:80;
    server_name ${DOMAIN} 120.48.178.102;

    location /.well-known/acme-challenge/ {
        root /var/www/certbot;
    }
    location / {
        return 301 https://\$host\$request_uri;
    }
}

server {
    listen 443 ssl;
    listen [::]:443 ssl;
    http2 on;
    server_name ${DOMAIN};

    client_max_body_size 20m;

    ssl_certificate     /etc/letsencrypt/live/${DOMAIN}/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/${DOMAIN}/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_prefer_server_ciphers off;

    location /api/ {
        proxy_pass http://backend:8000;
        proxy_set_header Host \$host;
        proxy_set_header X-Real-IP \$remote_addr;
        proxy_set_header X-Forwarded-For \$proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_read_timeout 300s;
    }

    location / {
        root /usr/share/nginx/html;
        try_files \$uri \$uri/ /index.html;
    }
}
NGINX

echo ">>> Starting renewer + reloading nginx…"
docker compose up -d certbot
docker compose exec web nginx -s reload

echo ">>> Done. https://${DOMAIN} should now serve the app."
