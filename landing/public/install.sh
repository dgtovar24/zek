#!/bin/sh
# Instala la CLI de Zek en Linux y macOS.
#
#   curl -fsSL __SITE__/install.sh | sh
#
# Descarga el paquete de la última versión, comprueba su SHA-256 y copia «zek»
# en /usr/local/bin si puedes escribir ahí o, si no, en ~/.local/bin. No usa sudo.
#
#   ZEK_INSTALL_DIR   carpeta de destino
#   ZEK_DOWNLOAD_URL  otro sitio del que descargar (un espejo, una versión fija)
#
# La suma detecta una descarga dañada, no a quien controle el sitio de descarga.
# Para comprobar también la firma: docs/verificar.md, en el repositorio.
set -eu

fail() { echo "zek: $*" >&2; exit 1; }

# Todo va en una función: si la descarga de este archivo se corta, no se ejecuta nada.
main() {
  url=${ZEK_DOWNLOAD_URL:-https://github.com/dgtovar24/zek/releases/latest/download}

  case $(uname -s) in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    *) fail "este instalador es para Linux y macOS. En Windows: __SITE__/#instalar" ;;
  esac
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) fail "no hay paquete para $(uname -m)" ;;
  esac
  # Una terminal bajo Rosetta dice x86_64 en un Mac con Apple Silicon.
  if [ "$os" = darwin ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then
    arch=arm64
  fi
  file=zek_${os}_$arch.tar.gz

  if command -v sha256sum >/dev/null 2>&1; then
    sum='sha256sum'
  elif command -v shasum >/dev/null 2>&1; then
    sum='shasum -a 256'
  else
    fail "hace falta sha256sum o shasum para comprobar la descarga"
  fi

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  trap 'exit 1' HUP INT TERM

  echo "Descargando $file"
  curl -fsSL -o "$tmp/SHA256SUMS" "$url/SHA256SUMS" ||
    fail "no se puede descargar de $url. Puede que todavía no haya ninguna versión publicada"
  curl -fsSL -o "$tmp/$file" "$url/$file" || fail "no se puede descargar $url/$file"

  want=$(awk -v f="$file" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS")
  have=$($sum "$tmp/$file" | cut -d ' ' -f 1)
  [ -n "$want" ] || fail "SHA256SUMS no incluye $file"
  [ "$want" = "$have" ] || fail "la suma SHA-256 no coincide. No se ha instalado nada"
  tar -xzf "$tmp/$file" -C "$tmp" zek

  dir=${ZEK_INSTALL_DIR:-}
  if [ -z "$dir" ]; then
    if [ -d /usr/local/bin ] && [ -w /usr/local/bin ]; then
      dir=/usr/local/bin
    else
      dir=${HOME:?}/.local/bin
    fi
  fi
  mkdir -p "$dir"
  # Copiar y renombrar: así funciona aunque haya un «zek» en marcha.
  cp "$tmp/zek" "$dir/.zek.new"
  chmod 0755 "$dir/.zek.new"
  mv -f "$dir/.zek.new" "$dir/zek"

  echo "Instalado en $dir/zek"
  case :$PATH: in
    *:"$dir":*) ;;
    *) echo "Añade esa carpeta a tu PATH:  export PATH=\"$dir:\$PATH\"" ;;
  esac
  echo
  echo "  zek login https://zek.tuempresa.com"
}

main
