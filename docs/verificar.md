# Verificar una versión

Cada versión la compila y la firma GitHub Actions a partir de su etiqueta, después de pasar todas las pruebas. No hay una clave privada que alguien pueda robar: [Sigstore](https://www.sigstore.dev/) certifica que la firma viene de ese flujo de este repositorio.

Necesitas [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) 3.

## CLI

Descarga el paquete, `SHA256SUMS` y `SHA256SUMS.sigstore.json` de la página de la versión y comprueba primero la firma y después el paquete:

```sh
cosign verify-blob SHA256SUMS \
  --bundle SHA256SUMS.sigstore.json \
  --certificate-identity-regexp '^https://github\.com/dgtovar24/zek/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --check --ignore-missing SHA256SUMS
```

La app de escritorio (`zek_desktop_…`) se comprueba igual: su resumen está en el mismo `SHA256SUMS`.

## Imagen

```sh
cosign verify ghcr.io/dgtovar24/zek:1.0.0 \
  --certificate-identity-regexp '^https://github\.com/dgtovar24/zek/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Para usarla en lugar de construirla, añade `ZEK_IMAGE=ghcr.io/dgtovar24/zek:1.0.0@sha256:…` a `deploy/.env`, con el resumen que muestra `cosign`, y arranca con `docker compose up -d --no-build`. Fijar el resumen impide que alguien cambie la imagen bajo la misma etiqueta.

El operador de Kubernetes se comprueba igual, con `ghcr.io/dgtovar24/zek-operator:1.1.0`. El archivo `zek_kubernetes.yaml` de cada versión está en `SHA256SUMS` y fija esa imagen por su resumen.

## Componentes

Cada versión incluye las listas de componentes en formato CycloneDX: `zek_image.cdx.json`, `zek_operator.cdx.json`, `zek_cli.cdx.json`, `zek_web.cdx.json` y `zek_desktop.cdx.json`. La de la imagen va además firmada junto a ella:

```sh
cosign verify-attestation ghcr.io/dgtovar24/zek:1.0.0 --type cyclonedx \
  --certificate-identity-regexp '^https://github\.com/dgtovar24/zek/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

## Repetir la compilación

Los paquetes de la CLI (no los de la app de escritorio) son reproducibles: con el mismo commit, la misma versión de Go y GNU tar salen iguales byte a byte.

```sh
git checkout v1.0.0
cli/release.sh 1.0.0
cat release/SHA256SUMS
```

## Publicar una versión

```sh
git tag v1.0.0 && git tag cli/v1.0.0
git push origin v1.0.0 cli/v1.0.0
```

La primera etiqueta lanza la publicación. La segunda es la que busca `go install`, porque el módulo de la CLI vive en la carpeta `cli/`.

Las firmas quedan en el registro público de Sigstore, con el nombre del repositorio y del flujo.
