#!/bin/sh
# Comprueba en un Mac que un paquete de la app se abre.
# Uso: desktop/scripts/smoke-macos.sh zek_desktop_darwin_….zip
set -eu
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
unzip -q "$1" -d "$dir"
codesign --verify --deep --strict "$dir/Zek.app"
"$dir/Zek.app/Contents/MacOS/Zek" &
app=$!
sleep 15
kill "$app" || { echo "✗ la app se ha cerrado sola" >&2; exit 1; }
wait "$app" || true
echo "✓ la app se abre en $(uname -m)"
