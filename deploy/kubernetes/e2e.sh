#!/bin/sh
# Prueba el operador de extremo a extremo: un clúster de kind, el servidor de
# Zek con Caddy y su propia CA, y los manifiestos de esta carpeta.
# Necesita kind, kubectl y las imágenes zek:local y zek-operator:local.
set -eu
root=$(cd "$(dirname "$0")/../.." && pwd)
work=$root/deploy/.e2e-kubernetes # contraseñas propias, aparte de las de producción
domain=zek.test
cluster=zek-e2e

mkdir -p "$work"
cp "$root"/deploy/docker-compose.yml "$root"/deploy/docker-compose.smoke.yml "$root"/deploy/Caddyfile "$root"/deploy/setup.sh "$work"
[ -e "$work/.env" ] || "$work/setup.sh" "$domain" > /dev/null
export ZEK_SUBNET=172.30.234.0/28 ZEK_TLS=internal KUBECONFIG="$work/kubeconfig"

compose() {
  docker compose --project-directory "$work" -p zek-e2e-k8s -f "$work/docker-compose.yml" -f "$work/docker-compose.smoke.yml" "$@"
}
stop() {
  status=$?
  [ "$status" -eq 0 ] || kubectl -n zek-operator logs deployment/zek-operator --tail 40 || true
  kind delete cluster --name "$cluster" > /dev/null 2>&1
  compose down --volumes --timeout 2 > /dev/null 2>&1
  exit "$status"
}
trap stop EXIT
trap 'exit 130' INT TERM

kind create cluster --name "$cluster" --wait 2m ${ZEK_E2E_KIND_CONFIG:+--config "$ZEK_E2E_KIND_CONFIG"}
compose up --detach --no-build --quiet-pull --wait zek caddy postgres valkey
# Los pods encuentran a Caddy por su nombre, como a un servidor de la empresa.
docker network connect --alias "$domain" kind "$(compose ps --quiet caddy)"
i=0
until compose cp caddy:/data/caddy/pki/authorities/local/root.crt "$work/ca.crt" > /dev/null 2>&1; do
  i=$((i + 1))
  [ "$i" -lt 30 ] || { echo "Caddy no ha creado su autoridad" >&2; exit 1; }
  sleep 1
done
token=$(compose logs --no-log-prefix zek | grep -oE '^  [A-Za-z0-9_-]{40,}$' | tail -1 | tr -d ' ')

# Cualquier imagen con «sleep» sirve de aplicación, y la de Valkey ya está
# descargada. Se construye otra porque kind no sabe cargar las que son para
# varias arquitecturas.
app=zek-e2e-app:local
echo "FROM $(docker inspect --format '{{.Config.Image}}' "$(compose ps --quiet valkey)")" | docker build --quiet --tag "$app" -
kind load docker-image --name "$cluster" zek-operator:local "$app"

mkdir -p "$work/manifests"
cp "$root"/deploy/kubernetes/*.yaml "$work/manifests"
cat > "$work/manifests/kustomization.yaml" <<'YAML'
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources: [crd.yaml, operator.yaml, restart.yaml]
images:
  - { name: ghcr.io/dgtovar24/zek-operator, newName: zek-operator, newTag: local }
YAML
kubectl apply -k "$work/manifests"
kubectl -n zek-operator rollout status deployment/zek-operator --timeout 90s

cd "$root/cli/operator"
ZEK_E2E_SERVER="https://$domain" ZEK_E2E_ADDR=127.0.0.1:8443 ZEK_E2E_CA="$work/ca.crt" ZEK_E2E_TOKEN="$token" ZEK_E2E_IMAGE="$app" \
  go test -count=1 -run '^TestCluster$' -v .

# La promesa de Zek: lo que hay en la base de datos no sirve de nada. El nombre
# del proyecto, que sí se guarda en claro, comprueba que la copia está completa.
compose exec -T postgres pg_dump -U zek_migrator zek > "$work/zek.sql"
grep -q tienda "$work/zek.sql" || { echo "✗ la copia de la base de datos está vacía" >&2; exit 1; }
hex=$(printf 'postgres://' | od -An -tx1 | tr -d ' \n') # así escribe pg_dump los bytes
if grep -qF -e 'postgres://' -e "$hex" "$work/zek.sql"; then
  echo "✗ el servidor de Zek ha guardado un valor en claro" >&2
  exit 1
fi
echo "✓ el servidor de Zek solo tiene bloques cifrados"
