#!/bin/sh
# Prueba de extremo a extremo: levanta la imagen de producción (zek:local) con
# una base de datos vacía, ejecuta Playwright y lo apaga todo.
# Uso: deploy/e2e.sh [argumentos de playwright]
# Con ZEK_E2E_FROM=IMAGEN empieza en esa versión y comprueba la actualización.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
work=$root/deploy/.e2e # contraseñas propias, aparte de las de producción
port=${ZEK_E2E_PORT:-8099}

mkdir -p "$work"
cp "$root"/deploy/docker-compose.yml "$root"/deploy/docker-compose.e2e.yml "$root"/deploy/Caddyfile "$root"/deploy/setup.sh "$work"
[ -e "$work/.env" ] || "$work/setup.sh" localhost > /dev/null
export ZEK_SUBNET=172.30.232.0/28 ZEK_E2E_PORT="$port"

compose() {
  docker compose --project-directory "$work" -p zek-e2e -f "$work/docker-compose.yml" -f "$work/docker-compose.e2e.yml" "$@"
}
stop() {
  status=$?
  [ "$status" -eq 0 ] || compose logs --no-log-prefix zek > "$work/zek.log" 2>&1 || true
  compose down --volumes --timeout 2 > /dev/null 2>&1
  exit "$status"
}
trap stop EXIT
trap 'exit 130' INT TERM

(export ZEK_IMAGE="${ZEK_E2E_FROM:-zek:local}"; compose up --detach --no-build --quiet-pull --wait zek)

ZEK_E2E_TOKEN=$(compose logs --no-log-prefix zek | grep -oE '^  [A-Za-z0-9_-]{40,}$' | tail -1 | tr -d ' ')
export ZEK_E2E_TOKEN ZEK_E2E_WORK="$work" ZEK_E2E_URL="http://localhost:$port" ZEK_E2E_CLI="${ZEK_E2E_CLI:-$root/bin/zek}"
export ZEK_E2E_DESKTOP="${ZEK_E2E_DESKTOP:-$root/desktop}"
export NODE_PATH="$ZEK_E2E_DESKTOP/node_modules" # el Electron con el que Playwright abre la app
cd "$root/frontend"
# La app de escritorio necesita una pantalla, aunque sea virtual.
screen=
[ "$(uname)" != Linux ] || [ -n "${DISPLAY:-}" ] || screen="xvfb-run -a"
$screen npx playwright test "$@"
