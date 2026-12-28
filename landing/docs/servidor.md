---
title: Instalar el servidor
description: Pon Zek en un servidor con Docker, con tu dominio y HTTPS.
---
<!--if:soon-->
> [!NOTE]
> El código todavía no es público. Estas órdenes servirán en cuanto salga la primera versión.
<!--/if-->

## Qué necesitas

- Un equipo con Docker y Compose 2.24 o posterior.
- Los puertos 80 y 443 libres.
- Un dominio que apunte a él, como `zek.tuempresa.com`. Para una red interna, mira [certificados](/docs/operacion/#certificados).

Zek no necesita correo, SMS ni cuentas de terceros, y no hace peticiones hacia fuera. Solo Caddy sale a Internet, para pedir el certificado.

## Instalar

```sh
git clone https://github.com/dgtovar24/zek.git
cd zek/deploy
./setup.sh zek.tuempresa.com
docker compose up -d --build
docker compose logs zek
```

`setup.sh` genera las contraseñas en `deploy/secrets` y la configuración en `deploy/.env`. La última orden muestra el token de arranque, que vale 15 minutos y un solo uso.

## Crear el primer administrador

Abre `https://zek.tuempresa.com/setup`, pega el token y crea la organización y tu cuenta. Si el token caducó:

```sh
docker compose exec zek /zek-server bootstrap
```

A partir de ahí el registro está cerrado: solo se entra con una [invitación](/docs/equipo/#invitar).

## Antes de usarlo en serio

1. **Guarda tu Recovery Kit** en papel.
2. **Copia `deploy/secrets` y `deploy/.env`** a un sitio seguro.
3. **Programa la copia** de la base de datos, y prueba a restaurarla. [Cómo hacerlo](/docs/operacion/#copias-de-seguridad).
4. **Activa el segundo factor** y [exígelo](/docs/organizacion/#políticas-de-seguridad) al resto.
5. **Invita a otra persona como administradora.** Con una sola, perder su acceso es perderlo todo.
6. Con tres personas, activa la [recuperación por quórum](/docs/organizacion/#recuperación-por-quórum).

## Usar la imagen publicada

Cada versión publica una imagen firmada, para no tener que construirla. Mira [verificar una versión](/docs/verificar/#imagen).
