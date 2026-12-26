#!/bin/sh
# Compila la CLI para todas las plataformas y deja los paquetes en release/.
# Con el mismo commit y la misma versión de Go sale siempre lo mismo, byte a byte.
# Uso: cli/release.sh VERSIÓN
set -eu
version=${1:?Uso: cli/release.sh VERSIÓN}
cd "$(dirname "$0")"
date=$(git log -1 --format=%ct)
out=$PWD/../release
mkdir -p "$out"

for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
  os=${target%/*}
  arch=${target#*/}
  name=zek
  [ "$os" != windows ] || name=zek.exe
  dir=$PWD/../bin/${os}_$arch
  mkdir -p "$dir"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
    -ldflags="-s -w -buildid= -X main.version=$version" -o "$dir/$name" ./cmd/zek
  install -m 0644 ../LICENSE "$dir/LICENSE"
  tar --sort=name --owner=0 --group=0 --numeric-owner --mode=u=rwX,go=rX --mtime="@$date" -c -C "$dir" "$name" LICENSE |
    gzip -n9 > "$out/zek_${os}_$arch.tar.gz"
done

cd "$out"
sha256sum zek_*.tar.gz | tee SHA256SUMS
