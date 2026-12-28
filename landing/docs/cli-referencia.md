---
title: Referencia de la CLI
description: Todas las órdenes, opciones, variables de entorno y códigos de salida de zek.
---
`zek ORDEN --help` muestra lo mismo en la terminal.

## Sesión

### zek login

```text
zek login [URL] [-u USUARIO] [--password-stdin]
```

Inicia sesión y la guarda en el llavero del sistema. Sin URL usa `ZEK_SERVER`. Nunca toma la dirección de `.zek.json`: un repositorio ajeno podría llevarte a otro servidor.

| Opción | Qué hace |
| --- | --- |
| `-u`, `--username` | Nombre de usuario, para no preguntarlo |
| `--password-stdin` | Lee la contraseña de la entrada estándar |

### zek logout

Cierra la sesión en el servidor y la borra del equipo, aunque el servidor no responda.

### zek status

Servidor, usuario, huella, cuándo caduca la sesión y proyecto de la carpeta.

## Proyecto

### zek init

```text
zek init [--org NOMBRE] [--project NOMBRE] [--env ENTORNO] [--force]
```

Crea `.zek.json` en la carpeta actual. Pregunta lo que no indiques.

| Opción | Qué hace |
| --- | --- |
| `--org` | Organización, si perteneces a varias |
| `--project` | Proyecto |
| `--env` | Entorno por defecto |
| `--force` | Reemplaza un `.zek.json` que ya exista |

## Ejecutar

### zek run

```text
zek run [-e ENTORNO] [--no-personal] [-q] -- PROGRAMA [ARGUMENTOS]
```

| Opción | Qué hace |
| --- | --- |
| `-e`, `--env` | Entorno. Por defecto, el de `.zek.json` |
| `--no-personal` | Usa solo los valores del equipo |
| `-q`, `--quiet` | No muestra de dónde salen los secretos |

El programa no hereda `ZEK_TOKEN`, `ZEK_TOKEN_FILE` ni `ZEK_KEYRING_PASSPHRASE`.

## Secretos

Todas admiten `-e`, `--env`.

| Orden | Qué hace | Opciones |
| --- | --- | --- |
| `zek secrets list` | Nombre, versión, fecha, autor, renovación y si tienes un valor personal. Sin valores | |
| `zek secrets get NOMBRE` | Escribe el valor en la salida estándar | `--personal`, `--raw` |
| `zek secrets set NOMBRE` | Crea o cambia. Pide el valor o lo lee de la entrada estándar | `--personal`, `--renew-at`, `-m`, `--confirm` |
| `zek secrets delete NOMBRE…` | Envía a la papelera. También `rm` | `--personal`, `-m`, `-y`, `--confirm` |
| `zek secrets trash` | Lo que hay en la papelera y cuándo desaparece | |
| `zek secrets restore NOMBRE…` | Lo recupera, con su historial | `-m`, `--confirm` |

| Opción | Qué hace |
| --- | --- |
| `--personal` | En `get`, usa tu valor si lo tienes. En `set` y `delete`, cambia solo el tuyo, que no pasa por la papelera |
| `--raw` | Muestra el valor sin resolver las [referencias](/docs/secretos/#usar-un-secreto-dentro-de-otro) |
| `--renew-at AAAA-MM-DD` | Fecha de renovación. Con `""`, la quita |
| `-m`, `--message` | Motivo, si el entorno [exige aprobación](/docs/proyectos/#exigir-que-otra-persona-apruebe) |
| `-y`, `--yes` | No pide confirmación |
| `--confirm` | Nombre del entorno protegido, para no preguntar |

### zek push

```text
zek push [ARCHIVO] [-e ENTORNO] [--keep-existing] [--prune] [-m MOTIVO] [-y] [--confirm ENTORNO]
```

Sube un `.env`. Sin archivo usa `.env`; con `-`, la entrada estándar. Un secreto hecho con referencias se deja como está si el archivo trae el mismo resultado.

| Opción | Qué hace |
| --- | --- |
| `--keep-existing` | Solo añade las claves que faltan |
| `--prune` | Envía a la papelera las que no están en el archivo |
| `-m`, `--message` | Motivo, si el entorno exige aprobación |
| `-y`, `--yes` | No pide confirmación |
| `--confirm` | Nombre del entorno protegido, para no preguntar |

### zek pull

```text
zek pull [-e ENTORNO] [--format env|json] [-o ARCHIVO] [--force] [--personal] [--raw]
```

| Opción | Qué hace |
| --- | --- |
| `--format` | `env`, de serie, o `json` |
| `-o`, `--output` | Archivo de destino, con permisos `0600`. Por defecto, la salida estándar |
| `--force` | Reemplaza el archivo si existe |
| `--personal` | Incluye tus valores personales |
| `--raw` | No resuelve las referencias a otros secretos |

## Revisar

### zek diff

```text
zek diff ENTORNO_A ENTORNO_B [--exit-code]
```

Qué secretos faltan en cada entorno y cuáles tienen otro valor, sin mostrarlos. No resuelve referencias ni tiene en cuenta los valores personales. Con `--exit-code`, termina con el código 1 si hay diferencias.

### zek scan

```text
zek scan [ARCHIVO O CARPETA…] [--all] [--install-hook]
```

Busca los valores de tus secretos en lo que has preparado con `git add`, o en los archivos que indiques. Termina con el código 1 si encuentra alguno.

| Opción | Qué hace |
| --- | --- |
| `--all` | Todos los archivos del repositorio |
| `--install-hook` | Lo ejecuta antes de cada commit de este repositorio |
| `--hook` | La que usa ese enlace: si no puede revisar, avisa y deja seguir |

## Agentes de IA

### zek mcp

```text
zek mcp [--dir CARPETA] [-e ENTORNO]…
```

Servidor MCP que enseña a un agente los nombres de los secretos, nunca los valores. Lo arranca el agente, no tú. Mira [agentes de IA](/docs/mcp/).

| Opción | Qué hace |
| --- | --- |
| `--dir` | Carpeta del proyecto. Por defecto, la actual |
| `-e`, `--env` | Entorno que puede ver. Se puede repetir. Por defecto, todos los tuyos |

## Opciones comunes

| Opción | Qué hace |
| --- | --- |
| `--ca-cert ARCHIVO` | Confía **solo** en esa autoridad de certificación. Igual que `ZEK_CA_CERT` |
| `-h`, `--help` | Ayuda de cada orden |
| `-v`, `--version` | Versión instalada |

No hay ninguna opción para saltarse la comprobación del certificado, ni para pasar la contraseña o el token como argumento.

## Variables de entorno

| Variable | Qué es |
| --- | --- |
| `ZEK_SERVER` | Dirección del servidor. Obligatoria con un Service Token |
| `ZEK_TOKEN` | Service Token |
| `ZEK_TOKEN_FILE` | Archivo que contiene el Service Token |
| `ZEK_CA_CERT` | Archivo PEM con la única autoridad en la que confiar |
| `ZEK_KEYRING_PASSPHRASE` | Frase con la que cifrar la sesión donde no hay llavero |
| `ZEK_KEYRING=file` | No usar el llavero del sistema |

Para saber a qué servidor ir, `zek` mira primero `ZEK_SERVER`, después `.zek.json` y por último el servidor en el que entraste la última vez.

## Códigos de salida

| Código | Significado |
| --- | --- |
| 0 | Todo bien |
| 1 | Error de `zek`. El motivo sale por la salida de errores. También si `zek scan` encuentra algo o `zek diff --exit-code` ve diferencias |
| 126 | `zek run`: el programa existe, pero no se puede ejecutar |
| 127 | `zek run`: el programa no existe |
| 128 + N | `zek run`: al programa lo terminó la señal N |

En cualquier otro caso, `zek run` devuelve el código de tu programa.

## Archivos

En `~/.config/zek` en Linux, `~/Library/Application Support/zek` en macOS y `%AppData%\zek` en Windows:

- `config.json`: el último servidor.
- `versions.json`: la versión más alta que has visto de cada secreto. Sirve para detectar un servidor que devuelve datos antiguos.
- La sesión cifrada, solo si no hay llavero.
