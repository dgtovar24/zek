#!/bin/sh
# Comprueba el despliegue de producción completo, con Caddy y su propia CA:
# TLS, cabeceras, aislamiento de red y auditoría.
# Necesita la imagen zek:local (make image).
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
work=$root/deploy/.smoke # contraseñas propias, aparte de las de producción
domain=zek.test

mkdir -p "$work"
cp "$root"/deploy/docker-compose.yml "$root"/deploy/docker-compose.smoke.yml "$root"/deploy/Caddyfile "$root"/deploy/setup.sh "$work"
[ -e "$work/.env" ] || "$work/setup.sh" "$domain" > /dev/null
export ZEK_SUBNET=172.30.233.0/28 ZEK_TLS=internal

compose() {
  docker compose --project-directory "$work" -p zek-smoke -f "$work/docker-compose.yml" -f "$work/docker-compose.smoke.yml" "$@"
}
stop() {
  status=$?
  [ "$status" -eq 0 ] || compose logs --tail 40 || true
  compose down --volumes --timeout 2 > /dev/null 2>&1
  exit "$status"
}
trap stop EXIT
trap 'exit 130' INT TERM

ok() { echo "✓ $1"; }
fail() { echo "✗ $1" >&2; exit 1; }
web() {
  curl --silent --show-error --noproxy '*' --cacert "$work/ca.crt" \
    --connect-to "$domain:80:127.0.0.1:8480" --connect-to "$domain:443:127.0.0.1:8443" "$@"
}

compose up --detach --no-build --quiet-pull --wait zek caddy postgres valkey
ok "todos los servicios arrancan sanos"

i=0
until compose cp caddy:/data/caddy/pki/authorities/local/root.crt "$work/ca.crt" > /dev/null 2>&1 &&
  web --output /dev/null "https://$domain/" 2> /dev/null; do
  i=$((i + 1))
  [ "$i" -lt 30 ] || fail "Caddy no sirve HTTPS"
  sleep 1
done

web --fail --tlsv1.3 "https://$domain/api/v1/status" > /dev/null || fail "la API no responde por TLS 1.3"
ok "la API responde por TLS 1.3"

if web --tls-max 1.2 --output /dev/null "https://$domain/" 2> /dev/null; then fail "acepta TLS 1.2"; fi
ok "rechaza TLS 1.2"

case $(web --output /dev/null --write-out '%{http_code} %{redirect_url}' "http://$domain/") in
  "308 https://$domain/"*) ok "HTTP redirige a HTTPS" ;;
  *) fail "HTTP no redirige a HTTPS" ;;
esac

headers=$(web --dump-header - --output /dev/null "https://$domain/" | tr -d '\r')
for h in "strict-transport-security: max-age=" "content-security-policy: default-src 'none'" \
  "x-content-type-options: nosniff" "referrer-policy: no-referrer" "cross-origin-opener-policy: same-origin"; do
  echo "$headers" | grep -qi "^$h" || fail "falta la cabecera $h"
done
if echo "$headers" | grep -qiE '^(server|via|x-powered-by):'; then fail "las cabeceras identifican el servidor"; fi
ok "cabeceras de seguridad"

if compose exec -T zek sh -c true > /dev/null 2>&1; then fail "la imagen tiene un shell"; fi
ok "la imagen no tiene shell"

compose exec -T postgres nc -z 127.0.0.1 5432 || fail "no se puede probar la red" # control: nc funciona
if compose exec -T postgres timeout 3 nc -w 2 1.1.1.1 443 < /dev/null > /dev/null 2>&1; then
  fail "la base de datos sale a Internet"
fi
ok "la base de datos no sale a Internet"

compose run --rm --no-deps -T migrate verify-audit-chain > /dev/null || fail "la cadena de auditoría no verifica"
ok "la cadena de auditoría verifica"
