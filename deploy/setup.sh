#!/bin/sh
# Genera las contraseñas y la configuración de Zek. Uso: ./setup.sh DOMINIO
set -eu
umask 077
cd "$(dirname "$0")"

domain=${1:-}
case $domain in
  '' | *[!A-Za-z0-9.-]*)
    echo "Uso: ./setup.sh zek.tuempresa.com   (o localhost, para probar)" >&2
    exit 2 ;;
esac
if [ -e secrets ] || [ -e .env ]; then
  echo "Ya hay una configuración en $(pwd). No se ha tocado nada:" >&2
  echo "si pierdes esas contraseñas, pierdes el acceso a la base de datos." >&2
  exit 1
fi

random() { head -c 32 /dev/urandom | od -An -vtx1 | tr -d ' \n'; }
save() { printf %s "$2" > "secrets/$1"; }

mkdir -p secrets certs
migrator=$(random)
app=$(random)
valkey=$(random)
save postgres_password "$migrator"
save app_db_password "$app"
save valkey_password "$valkey"
save server_secret "$(head -c 32 /dev/urandom | base64)"
save database_url "postgres://zek_app:$app@postgres:5432/zek?sslmode=disable"
save migrator_database_url "postgres://zek_migrator:$migrator@postgres:5432/zek?sslmode=disable"
save valkey_url "redis://:$valkey@valkey:6379/0"
# La carpeta es 0700: nadie más del equipo entra. Los archivos se pueden leer
# para que lo hagan los usuarios sin privilegios de los contenedores.
chmod 0444 secrets/*
chmod 0755 certs

cat > .env <<ENV
ZEK_DOMAIN=$domain
# Certificado: vacío = automático. «internal» = CA propia de Caddy. Uno tuyo:
# «/certs/cert.pem /certs/key.pem», con esos archivos en deploy/certs.
ZEK_TLS=
# Cámbiala si choca con otra red de Docker.
ZEK_SUBNET=172.30.231.0/28
ENV

cat <<FIN
Listo. Ahora:

  docker compose up -d --build
  docker compose logs zek        # muestra el token del primer administrador

y abre https://$domain/setup

Guarda una copia de deploy/secrets en un sitio seguro.
FIN
