#!/usr/bin/env bash
# Build + publikacja Vigora na VPS slyk jako vigor.slyk.pl.
# Uruchamiaj z czystego, aktualnego `main` (to, co jest na produkcji, musi być w main).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
HOST="${DEPLOY_HOST:-91.205.75.145}"
SSH_KEY="${SSH_KEY:-$HOME/.ssh/id_ed25519}"
SSH=(ssh -i "$SSH_KEY" -o BatchMode=yes "root@$HOST")
SCP=(scp -i "$SSH_KEY" -o BatchMode=yes)
REMOTE_DIR=/opt/vigor
DOMAIN=vigor.slyk.pl
NGINX_NAME=nginx-$DOMAIN
VAULT="${VAULT:-$HOME/Developer/Projects/slyk-sekrety/slyk.env}"

cd "$ROOT"

echo "==> Testy + build linux/amd64"
go test ./...
mkdir -p "$ROOT/bin"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w" -o "$ROOT/bin/vigor-linux" ./cmd/vigor

echo "==> Przygotowanie $HOST:$REMOTE_DIR"
"${SSH[@]}" "id vigor >/dev/null 2>&1 || useradd --system --home '$REMOTE_DIR' --shell /usr/sbin/nologin vigor
mkdir -p '$REMOTE_DIR/data'
if [ ! -f '$REMOTE_DIR/vigor.env' ]; then
  umask 077
  printf 'ADDR=127.0.0.1:8094\nVIGOR_SESSION_SECRET=%s\n' \"\$(openssl rand -hex 32)\" > '$REMOTE_DIR/vigor.env'
fi
chmod 600 '$REMOTE_DIR/vigor.env'"

# Klucz Gemini: dopisz z sejfu, jeśli na serwerze go nie ma (przez stdin, nie w argumentach).
if ! "${SSH[@]}" "grep -q '^VIGOR_GEMINI_KEY=.' '$REMOTE_DIR/vigor.env'"; then
  KEY="$(grep -E '^(VIGOR|GOWHERE)_GEMINI_KEY=' "$VAULT" 2>/dev/null | head -1 | cut -d= -f2- || true)"
  if [ -n "$KEY" ]; then
    echo "==> Dopisuję VIGOR_GEMINI_KEY z sejfu"
    printf 'VIGOR_GEMINI_KEY=%s\n' "$KEY" | "${SSH[@]}" "cat >> '$REMOTE_DIR/vigor.env'"
  else
    echo "WARN: brak klucza Gemini w sejfie — generator AI będzie wyłączony"
  fi
fi

echo "==> Upload binarki (kopia poprzedniej: vigor.bak)"
"${SCP[@]}" "$ROOT/bin/vigor-linux" "root@$HOST:$REMOTE_DIR/vigor.new"
"${SSH[@]}" "cd '$REMOTE_DIR' && { [ -f vigor ] && cp -p vigor vigor.bak || true; } && mv -f vigor.new vigor && chmod 755 vigor && chown -R vigor:vigor '$REMOTE_DIR'"

echo "==> Zdjęcia ćwiczeń (jednorazowo, ~120 MB)"
if ! "${SSH[@]}" "test -f '$REMOTE_DIR/media/ex/Barbell_Squat/1.jpg'"; then
  "${SSH[@]}" "bash -s '$REMOTE_DIR/media'" < "$ROOT/deploy/fetch-exercise-media.sh"
  "${SSH[@]}" "chown -R vigor:vigor '$REMOTE_DIR/media'"
fi

echo "==> systemd"
"${SCP[@]}" "$ROOT/deploy/vigor.service" "root@$HOST:/etc/systemd/system/vigor.service"
"${SSH[@]}" "systemctl daemon-reload && systemctl enable vigor >/dev/null 2>&1; systemctl restart vigor && sleep 1 && systemctl is-active vigor"

echo "==> nginx + TLS"
if ! "${SSH[@]}" "test -f /etc/letsencrypt/live/$DOMAIN/fullchain.pem"; then
  "${SCP[@]}" "$ROOT/deploy/$NGINX_NAME.http.conf" "root@$HOST:/etc/nginx/sites-available/$NGINX_NAME"
  "${SSH[@]}" "ln -sfn /etc/nginx/sites-available/$NGINX_NAME /etc/nginx/sites-enabled/$NGINX_NAME && nginx -t && systemctl reload nginx"
  "${SSH[@]}" "certbot certonly --nginx -d '$DOMAIN' --non-interactive --agree-tos -m admin@slyk.pl"
fi
"${SCP[@]}" "$ROOT/deploy/$NGINX_NAME.conf" "root@$HOST:/etc/nginx/sites-available/$NGINX_NAME"
"${SSH[@]}" "ln -sfn /etc/nginx/sites-available/$NGINX_NAME /etc/nginx/sites-enabled/$NGINX_NAME && nginx -t && systemctl reload nginx"

echo "==> Test produkcji"
curl -fsS "https://$DOMAIN/healthz" && echo
curl -fsS -o /dev/null -w 'login: %{http_code}\n' "https://$DOMAIN/login"
echo "Gotowe: https://$DOMAIN/"
