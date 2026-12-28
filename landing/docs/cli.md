---
title: Usar la CLI
description: Instalar zek, vincular una carpeta y ejecutar programas con sus secretos en memoria.
---
`zek` descifra los secretos en tu equipo y se los pasa a tus programas. También sirve para leerlos y cambiarlos sin abrir la web.

## Instalar

<!--if:soon-->
> [!NOTE]
> La primera versión todavía no está publicada. Estas órdenes servirán en cuanto salga.
<!--/if-->

**macOS y Linux:**

```sh
curl -fsSL __SITE__/install.sh | sh
```

El [instalador](/install.sh) descarga la última versión, comprueba su suma SHA-256 y copia `zek` en `/usr/local/bin` o, si no puede escribir ahí, en `~/.local/bin`. No usa `sudo`.

**Windows**, en PowerShell:

```powershell
curl.exe -fLO https://github.com/dgtovar24/zek/releases/latest/download/zek_windows_amd64.tar.gz
tar -xf zek_windows_amd64.tar.gz zek.exe
```

Después mueve `zek.exe` a una carpeta que esté en tu `PATH`.

**Con Go:**

```sh
go install github.com/dgtovar24/zek/cli/cmd/zek@latest
```

Para comprobar también la firma, mira [verificar una versión](/docs/verificar/).

## Entrar

```sh
zek login https://zek.tuempresa.com
```

Pide usuario, contraseña maestra y, si lo tienes activado, el código de tu app autenticadora o uno de respaldo. La contraseña no se envía ni se guarda.

La sesión queda en el llavero del sistema: Llaveros en macOS, Administrador de credenciales en Windows o Secret Service en Linux. Si no hay llavero, va a un archivo cifrado; en un servidor compartido, protégelo con una frase en `ZEK_KEYRING_PASSPHRASE`.

`zek status` muestra tu sesión, tu huella y el proyecto de la carpeta. `zek logout` cierra la sesión.

## Vincular una carpeta

```sh
cd mi-proyecto
zek init
```

Eliges el proyecto y se crea `.zek.json`:

```json
{
  "server": "https://zek.tuempresa.com",
  "org_id": "…",
  "project_id": "…",
  "project": "Tienda",
  "environment": "dev"
}
```

No contiene secretos. **Súbelo a git** y el resto del equipo no tendrá que hacer `zek init`. Sirve también para las subcarpetas.

El entorno por defecto es el primero que no esté protegido. Para otro, `zek init --env staging`.

## Ejecutar un programa

```sh
zek run -- npm run dev
zek run --env staging -- ./migrar.sh
```

Lo que va después de `--` es tu programa con sus argumentos. Recibe las variables que ya tenías más los secretos; si un nombre se repite, gana el secreto.

- No se escribe nada en disco.
- Las señales, como `Ctrl C` o `SIGTERM`, llegan a tu programa, y `zek` termina con su mismo código de salida. Funciona como primer proceso de un contenedor.
- Los secretos se leen al arrancar. Si cambia alguno, reinicia el programa.

Si necesitas usar un secreto dentro de la propia orden, deja que lo resuelva una shell lanzada por `zek`, no la tuya:

```sh
zek run -- sh -c 'psql "$DATABASE_URL"'
```

> [!NOTE]
> Una vez en marcha, el programa tiene los secretos en su entorno, como con cualquier `.env`. Otros procesos de tu mismo usuario pueden leerlo.

## Leer y cambiar secretos

```sh
zek secrets list                       # solo los nombres
zek secrets get STRIPE_KEY             # el valor
zek secrets set STRIPE_KEY             # pide el valor sin mostrarlo
zek secrets set TLS_CERT < cert.pem    # o lo lee de un archivo
zek secrets delete CLAVE_VIEJA         # borra también su historial
```

El valor nunca va en la línea de órdenes, porque quedaría en el historial de la terminal.

## Subir y descargar un .env

```sh
zek push .env --env dev
```

Enseña qué se va a crear y qué va a cambiar, y pregunta antes de guardar. Por defecto actualiza las claves que ya existen y no borra ninguna:

- `--keep-existing` solo añade las que faltan.
- `--prune` borra del entorno las que no están en el archivo.

Para el camino contrario:

```sh
zek pull -o .env.local             # como .env
zek pull --format json             # por la salida estándar
```

El resultado va **en claro**. Bórralo cuando no lo necesites. Si git no ignora ese archivo, `zek` te avisa.

## Entornos protegidos

Antes de cambiar algo en un entorno protegido hay que escribir su nombre. En un script, pásalo con `--confirm`:

```sh
zek push .env.prod --env prod --confirm prod
```

Ejecutar programas o leer no pide confirmación.

## La primera vez con un compañero

`zek` comprueba quién cifró para ti la clave de cada entorno. Si es alguien cuya huella no has confirmado, la muestra y te pregunta. Pídele que te la lea y acepta solo si coincide. Si no hay una terminal en la que preguntar, se detiene.

## Formato del archivo .env

La web y la CLI lo leen igual:

```sh
# Los comentarios se ignoran
SIMPLE=valor
export CON_EXPORT=valor
CON_ESPACIOS="dos palabras"          # las comillas no forman parte del valor
LITERAL='sin $cambios ni \n'
VARIAS_LINEAS="-----BEGIN KEY-----
abc
-----END KEY-----"
```

- Entre comillas dobles, `\n` es un salto de línea y `\"` una comilla. Entre comillas simples no se interpreta nada.
- **No se sustituyen variables.** `URL=$HOST/api` se guarda tal cual, porque el resultado dependería del equipo.
- Si una clave se repite, vale la última.
- Si `zek push` no entiende una línea, dice cuál y no sube nada.

## Límites

La CLI no gestiona miembros, entornos ni Service Tokens: eso se hace en la web. Tampoco puede usar passkeys.
