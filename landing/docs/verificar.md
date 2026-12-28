---
title: Verificar una versión
description: Comprobar la firma de la CLI y de la imagen, y ver de qué están hechas.
---
Cada versión la compila y la firma GitHub Actions a partir de su etiqueta, después de pasar todas las pruebas. No hay una clave privada que alguien pueda robar: [Sigstore](https://www.sigstore.dev/) certifica que la firma viene de ese flujo del repositorio de Zek.

Necesitas [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) 3.

## CLI

Descarga el paquete, `SHA256SUMS` y `SHA256SUMS.sigstore.json` de la [página de la versión](https://github.com/dgtovar24/zek/releases/latest) y comprueba primero la firma y después el paquete:

```sh
cosign verify-blob SHA256SUMS \
  --bundle SHA256SUMS.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/dgtovar24/zek/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --check --ignore-missing SHA256SUMS
```

La [app de escritorio](/docs/escritorio/) (`zek_desktop_…`) y el archivo `zek_kubernetes.yaml` del [operador](/docs/kubernetes/) se comprueban igual: están en el mismo `SHA256SUMS`.

## Imagen

```sh
cosign verify ghcr.io/dgtovar24/zek:1.1.0 \
  --certificate-identity-regexp '^https://github\.com/dgtovar24/zek/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Para usarla en lugar de construirla, añade `ZEK_IMAGE=ghcr.io/dgtovar24/zek:1.1.0@sha256:…` a `deploy/.env`, con el resumen que muestra `cosign`, y arranca con `docker compose up -d --no-build`. Fijar el resumen impide que alguien cambie la imagen bajo la misma etiqueta.

La del operador de Kubernetes se comprueba igual, con `ghcr.io/dgtovar24/zek-operator:1.1.0`.

## Componentes

Cada versión incluye las listas de componentes en formato CycloneDX: `zek_image.cdx.json`, `zek_operator.cdx.json`, `zek_cli.cdx.json`, `zek_web.cdx.json` y `zek_desktop.cdx.json`. La de la imagen va además firmada junto a ella:

```sh
cosign verify-attestation ghcr.io/dgtovar24/zek:1.1.0 --type cyclonedx \
  --certificate-identity-regexp '^https://github\.com/dgtovar24/zek/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

## Repetir la compilación

Los paquetes de la CLI son reproducibles, los de la app de escritorio no: con el mismo commit, la misma versión de Go y GNU tar salen iguales byte a byte.

```sh
git checkout v1.1.0
cli/release.sh 1.1.0
cat release/SHA256SUMS
```
