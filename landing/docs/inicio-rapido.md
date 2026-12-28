---
title: Inicio rápido
description: Instala Zek en tu ordenador, crea un proyecto y ejecuta un programa con sus secretos en memoria.
---
Vas a poner Zek en marcha en tu ordenador, guardar un secreto y pasárselo a un programa. Necesitas [Docker](https://docs.docker.com/get-started/get-docker/) con Compose 2.24 o posterior, git y los puertos 80 y 443 libres.

<!--if:soon-->
> [!NOTE]
> La primera versión todavía no está publicada. Las descargas de esta página servirán en cuanto salga.
<!--/if-->

## 1. Arranca el servidor

```sh
git clone https://github.com/dgtovar24/zek.git
cd zek/deploy
./setup.sh localhost
docker compose up -d --build
docker compose logs zek
```

La última orden muestra el **token de arranque**. Vale 15 minutos y un solo uso. Si se te pasa, pide otro:

```sh
docker compose exec zek /zek-server bootstrap
```

## 2. Crea tu cuenta

1. Abre `https://localhost/setup`. El navegador avisará de que no conoce el certificado: es normal en `localhost`, porque lo crea tu propio servidor.
2. Pega el token, pon nombre a la organización y elige usuario y contraseña maestra. El usuario no se puede cambiar después.
3. Guarda el **Recovery Kit** que aparece. Es lo único que te devuelve el acceso si olvidas la contraseña, y se muestra una sola vez.

> [!WARNING]
> Nadie puede restablecer tu contraseña maestra, tampoco quien administra el servidor. Sin contraseña y sin Recovery Kit, tus claves se pierden.

## 3. Crea un proyecto

En **Proyectos**, crea uno. Zek propone tres entornos, Development, Staging y Production, y genera una clave distinta para cada uno. En la CLI se llaman `dev`, `staging` y `prod`.

![Lista de proyectos en la web de Zek](/img/docs/proyectos.webp)

## 4. Instala la CLI

En macOS y Linux:

```sh
curl -fsSL __SITE__/install.sh | sh
```

Para Windows y otras opciones, mira [instalar la CLI](/docs/cli/#instalar).

Como el certificado de `localhost` es propio, dile a la CLI que confíe en él. Desde `zek/deploy`:

```sh
docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt zek-ca.crt
export ZEK_CA_CERT="$PWD/zek-ca.crt"
```

Con un dominio público, este paso no hace falta.

## 5. Usa tus secretos

```sh
zek login https://localhost
cd ~/mi-proyecto
zek init
zek secrets set SALUDO            # te pide el valor sin mostrarlo
zek run -- printenv SALUDO
```

La última orden imprime el valor: `zek run` lo descifró en memoria y se lo pasó al programa. No ha escrito nada en disco.

Si ya tienes un `.env`, súbelo entero con `zek push .env`. Antes de guardar, te enseña qué va a cambiar.

## Y ahora

- Entiende las [ideas básicas](/docs/conceptos/): entornos, claves y huellas.
- [Invita a tu equipo](/docs/equipo/).
- Pon Zek en un [servidor de verdad](/docs/servidor/), con dominio y copias de seguridad.

Para quitar la prueba, con todos sus datos, ejecuta en `zek/deploy`:

```sh
docker compose down --volumes
```
