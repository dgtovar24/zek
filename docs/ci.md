# Zek en CI/CD

Un programa sin nadie delante usa un **Service Token**: da acceso a un solo entorno, caduca siempre y se puede revocar al momento. Puede ser de solo lectura y aceptar solo algunas IP.

## Crear el token

En la web, entra en el proyecto, abre **Service Tokens** y crea uno para el entorno. Se muestra una única vez, con esta forma:

```text
zek_st_<identificador>.<secreto>.<clave>
```

La última parte es la clave que abre el entorno y **nunca viaja al servidor**: la CLI la usa en memoria y envía solo las dos primeras. Por eso, si pierdes el token, ni el servidor puede volver a mostrártelo.

Guárdalo en el almacén de secretos de tu CI con el nombre `ZEK_TOKEN`. Con un token, la CLI exige además la dirección del servidor en `ZEK_SERVER`. Nunca la toma de `.zek.json`, porque un cambio en ese archivo podría llevarse el token a otro sitio.

## Qué versión de la CLI instalar

La misma que tu servidor: si no coinciden, la CLI se detiene y dice cuál hay que actualizar. Los ejemplos de esta página usan la 1.1.0. La web de tu servidor los muestra, en **Service Tokens y CLI**, ya con su versión y su dirección.

## GitHub Actions

```yaml
name: Deploy
on:
  push:
    branches: [main]
permissions:
  contents: read
jobs:
  deploy:
    runs-on: ubuntu-latest
    env:
      ZEK_SERVER: https://zek.tuempresa.com
      ZEK_TOKEN: ${{ secrets.ZEK_TOKEN }}
    steps:
      - uses: actions/checkout@v7
      - run: |
          curl -fsSL https://github.com/dgtovar24/zek/releases/download/v1.1.0/zek_linux_amd64.tar.gz | tar -xz zek
          sudo install -m 0755 zek /usr/local/bin/zek
      - run: zek run -- ./deploy.sh
```

## GitLab CI

Guarda `ZEK_TOKEN` en **Settings > CI/CD > Variables** como «Masked» y «Protected».

```yaml
deploy:
  image: debian:stable-slim
  variables:
    ZEK_SERVER: https://zek.tuempresa.com
  before_script:
    - apt-get update && apt-get install -y ca-certificates curl
    - curl -fsSL https://github.com/dgtovar24/zek/releases/download/v1.1.0/zek_linux_amd64.tar.gz | tar -xz -C /usr/local/bin zek
  script:
    - zek run -- ./deploy.sh
```

## Docker

La imagen lleva la CLI, nunca los secretos: se descifran al arrancar.

```dockerfile
FROM node:24-slim
ADD https://github.com/dgtovar24/zek/releases/download/v1.1.0/zek_linux_amd64.tar.gz /tmp/zek.tgz
RUN tar -xzf /tmp/zek.tgz -C /usr/local/bin zek && rm /tmp/zek.tgz
WORKDIR /app
COPY . .
ENV ZEK_SERVER=https://zek.tuempresa.com
ENTRYPOINT ["zek", "run", "--"]
CMD ["node", "server.js"]
```

Pasa el token como archivo. Como variable quedaría a la vista en `docker inspect`.

```sh
docker run --mount type=bind,src=./zek_token,dst=/run/secrets/zek_token,ro \
  -e ZEK_TOKEN_FILE=/run/secrets/zek_token mi-app
```

## Kubernetes

Tiene su propia guía: [operador de Kubernetes](kubernetes.md).

## Recomendaciones

- **[Comprueba la firma](verificar.md)** de la CLI en los procesos importantes, y no uses `latest`: cambia sin avisar y dejaría de coincidir con tu servidor.
- **Un token por uso.** Así puedes revocar uno sin parar el resto y sabes en la auditoría quién leyó qué.
- **Solo lectura** salvo que el proceso tenga que escribir secretos.
- **No ejecutes código de desconocidos con el token delante.** En GitHub, los secretos no llegan a las propuestas de otros repositorios: no lo cambies con `pull_request_target`.
- **Los tokens siguen valiendo al rotar la clave del entorno.** Se anulan los que creó la persona a la que sacas. Si alguien pudo copiar otro, revócalo: sacar a esa persona no lo hace por ti. Al rotar puedes marcar que se anulen todos.
- **Un entorno que exige aprobación no acepta cambios de un token**, aunque sea de escritura.
- **Evita `zek pull`** en CI: deja una copia en claro en el disco. `zek run` no.
