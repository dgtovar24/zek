# CLI: `zek`

Descifra en tu equipo y pasa los secretos a tus programas. `zek ORDEN --help` tiene los detalles y ejemplos de cada orden; aquí está el conjunto y el porqué.

## Órdenes

| Orden | Qué hace |
| --- | --- |
| `zek login [URL]` | Inicia sesión. Pide la contraseña sin mostrarla y, si hace falta, el código TOTP o de respaldo. `-u`, `--password-stdin` |
| `zek logout` | Cierra la sesión en el servidor y la borra del equipo |
| `zek status` | Sesión, tu huella y el proyecto de esta carpeta |
| `zek init` | Crea `.zek.json`. `--org`, `--project`, `--env`, `--force` |
| `zek run -- PROGRAMA` | Ejecuta el programa con los secretos en su entorno. `--no-personal`, `-q` |
| `zek secrets list` | Solo los nombres |
| `zek secrets get NOMBRE` | El valor, por la salida estándar. `--personal`, `--raw` |
| `zek secrets set NOMBRE` | Pide el valor sin mostrarlo, o lo lee de la entrada estándar. `--personal`, `--renew-at AAAA-MM-DD` |
| `zek secrets delete NOMBRE…` | Envía a la papelera, donde duran 30 días. `--personal` borra solo tus valores |
| `zek secrets trash` | Lo que hay en la papelera |
| `zek secrets restore NOMBRE…` | Lo devuelve, con su historial |
| `zek push [ARCHIVO]` | Cifra y sube un `.env`. Enseña antes los cambios. `--keep-existing`, `--prune` |
| `zek pull` | Descarga como `.env` o JSON. `--format`, `-o`, `--force`, `--personal`, `--raw` |
| `zek diff A B` | Qué falta en cada entorno y qué valores son distintos, sin mostrarlos. `--exit-code` |
| `zek scan` | Busca tus secretos en lo que vas a confirmar con git. `--all`, `--install-hook` |

`-e` o `--env` elige el entorno. Sin ella se usa el de `.zek.json`.

`zek mcp` es un servidor MCP para agentes de IA: les enseña los nombres de los secretos, nunca los valores. `--dir`, `-e`. Tiene su propia [guía](mcp.md).

Los entornos protegidos piden escribir su nombre antes de cambiar nada. En un script, `--confirm NOMBRE`. Para el resto de preguntas, `-y`.

Si el entorno exige aprobación, las órdenes que cambian secretos envían una propuesta en lugar de guardar. `-m` añade el motivo. Se aprueban en la web. Con un Service Token fallan, porque un token no puede proponer.

### `zek run`

- El programa hereda el entorno actual más los secretos. Si un nombre se repite, gana el secreto.
- No hereda `ZEK_TOKEN`, `ZEK_TOKEN_FILE` ni `ZEK_KEYRING_PASSPHRASE`.
- `zek` devuelve su mismo código de salida: 127 si no existe el programa, 126 si no se puede ejecutar y 128 más el número si lo mató una señal.
- Las señales (`SIGTERM`, `SIGHUP`…) se le reenvían, así que funciona como primer proceso de un contenedor.
- Tus **valores personales** sustituyen a los del equipo. `zek` dice cuántos ha usado, y `--no-personal` los ignora. Con un Service Token no hay.
- Las **referencias** `${{OTRO}}` se resuelven antes. Si una no se puede, el programa no arranca.

`get` y `pull` no usan los valores personales salvo que se lo pidas, para que nadie comparta el suyo por error.

### `zek scan`

Descifra los secretos del proyecto a los que tienes acceso y busca sus valores en los archivos, todo en tu equipo. Sin argumentos mira lo que has añadido con `git add`; con `--all`, el repositorio entero; con rutas, esos archivos. También los reconoce en base64, codificados para una URL, escapados en JSON y, si son claves PEM, línea a línea.

Dice archivo, línea y nombre, nunca el valor, y termina con el código 1 si encuentra algo. No busca valores de menos de 8 caracteres, palabras corrientes, direcciones sin credenciales ni los secretos con la etiqueta `público`.

`--install-hook` lo ejecuta antes de cada commit. Si en ese momento no puede mirar, por ejemplo sin conexión, avisa y deja seguir. Es una red de seguridad, no una garantía: `git commit --no-verify` se la salta.

## Configuración

`.zek.json` vincula una carpeta a un proyecto. Se busca hacia arriba desde la carpeta actual. No contiene secretos y está pensado para subirlo a git:

```json
{
  "server": "https://zek.tuempresa.com",
  "org_id": "…",
  "project_id": "…",
  "project": "Tienda",
  "environment": "dev"
}
```

| Variable | Qué es |
| --- | --- |
| `ZEK_SERVER` | Dirección del servidor. Obligatoria con un Service Token |
| `ZEK_TOKEN` | Service Token |
| `ZEK_TOKEN_FILE` | Archivo que contiene el Service Token |
| `ZEK_CA_CERT` | Archivo PEM con la única autoridad en la que confiar. Igual que `--ca-cert` |
| `ZEK_KEYRING_PASSPHRASE` | Frase con la que cifrar la sesión donde no hay llavero |
| `ZEK_KEYRING=file` | No usar el llavero del sistema |

## Decisiones de seguridad

**Nada sensible como argumento.** No existen `--password` ni `--token`: quedarían en `ps` y en el historial. Se leen de la terminal, de la entrada estándar o del entorno.

**La sesión, en el llavero del sistema:** Llaveros de macOS, Administrador de credenciales de Windows o Secret Service en Linux. Si no hay ninguno, en un archivo `0600` cifrado:

- con `ZEK_KEYRING_PASSPHRASE`, con una clave derivada de ella por Argon2id;
- sin ella, con una clave aleatoria que se guarda en `XDG_RUNTIME_DIR` (en RAM, se pierde al reiniciar) o, si no existe, junto al archivo. En ese último caso el cifrado solo evita que se lea por accidente: quien copie la carpeta entera puede abrirlo. Usa una frase en servidores compartidos.

Se guarda la sesión y la MasterKey, nunca la contraseña. La MasterKey solo abre las claves que entrega el servidor a esa sesión: al revocarla, lo guardado deja de servir.

**El servidor lo eliges tú.** `zek login` y los Service Tokens no leen la dirección de `.zek.json`. Si lo hicieran, un repositorio malicioso podría apuntar a otro servidor y llevarse la contraseña o el token.

**TLS sin excepciones.** 1.2 como mínimo, sin forma de desactivar la comprobación y sin seguir redirecciones. `http://` solo vale para `localhost`. `--ca-cert` sustituye a las autoridades del sistema, no se suma a ellas.

**Las mismas comprobaciones que la web.** La CLI verifica quién firmó cada clave de entorno contra tus huellas confirmadas. Si aparece alguien nuevo, muestra la huella y pregunta. Si no hay terminal, se detiene. Si una huella cambió, se detiene siempre.

**El servidor no puede retroceder.** En `versions.json` se anota la versión más alta vista de cada secreto. Si el servidor devuelve otra anterior, la orden falla. Tras restaurar una copia de seguridad hay que borrar ese archivo a mano.

**No trabaja a medias con otra versión.** Cliente y servidor se dicen su versión de la API en la cabecera `X-Zek-Api`. Si el servidor es más antiguo, la CLI se detiene en la primera respuesta. Si lo es la CLI, el servidor no la atiende. Así no anuncia, por ejemplo, que algo va a la papelera cuando un servidor sin papelera lo está borrando.

**Sin rastro en disco.** `zek run` no escribe archivos. La CLI desactiva los volcados de memoria (`RLIMIT_CORE=0`) y, en Linux, impide que otros procesos del mismo usuario lean su memoria (`PR_SET_DUMPABLE=0`). Sobrescribe las claves al terminar. El programa que lanza no hereda ninguna de esas protecciones: el entorno de un proceso lo puede leer cualquier otro del mismo usuario.

**Lo que viene del servidor se limpia** antes de mostrarlo, para que un nombre no pueda incluir códigos de control de la terminal.

## Formato `.env`

La web y la CLI usan el mismo analizador, probado con los mismos [casos](dotenv-vectors.json). Admite `export`, comentarios, comillas simples y dobles, y valores de varias líneas entre comillas. No sustituye variables (`$OTRA` queda tal cual), porque el resultado dependería del equipo. Para componer un valor con otros están las [referencias](zek_crypto_protocol.md#referencias), que solo miran dentro del entorno. `zek pull` las entrega ya resueltas y `zek push` las conserva si el archivo trae el mismo resultado. Si `zek push` no entiende una línea, dice cuál y no sube nada.

## Límites

- La terminal no puede usar passkeys. Si tu segundo factor es solo una passkey, activa también una app de autenticación.
- La CLI no gestiona miembros, entornos ni tokens, ni aprueba propuestas. Eso se hace en la web.
