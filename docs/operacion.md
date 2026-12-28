# Operar Zek

Los comandos se ejecutan en `deploy/`. Para instalar, mira el [README](../README.md#instalar-el-servidor).

## Qué hay en marcha

| Servicio | Qué hace | Red |
| --- | --- | --- |
| `caddy` | Único puerto abierto. TLS 1.3 y certificados | `edge`, `app` |
| `zek` | API y web. Sin shell, sin root, disco de solo lectura | `app`, `data` |
| `migrate` | Aplica las migraciones y termina | `data` |
| `postgres` | Los datos | `data` |
| `valkey` | Sesiones, límites y códigos ya usados. Nada permanente | `data` |

`app` y `data` no tienen salida a Internet. Zek no hace ninguna petición hacia fuera.

## Certificados

`ZEK_TLS`, en `deploy/.env`, decide de dónde sale el certificado. Tras cambiarlo, `docker compose up -d`.

| Situación | Valor |
| --- | --- |
| Dominio público | Vacío. Caddy lo pide a Let's Encrypt y lo renueva |
| Red interna o sin Internet | `internal`. Caddy crea su propia autoridad |
| Certificado de tu empresa | `/certs/cert.pem /certs/key.pem`, con esos archivos en `deploy/certs` |

Con `internal`, cada equipo tiene que confiar en la autoridad de Caddy. Cópiala y repártela por un canal de confianza:

```sh
docker compose cp caddy:/data/caddy/pki/authorities/local/root.crt zek-ca.crt
```

En la CLI, `ZEK_CA_CERT=zek-ca.crt` (o `--ca-cert`) hace que confíe **solo** en esa autoridad. No hay forma de saltarse la comprobación del certificado.

### Detrás de otro proxy

Zek toma la IP del cliente de `X-Forwarded-For` solo cuando se la da un proxy de `ZEK_TRUSTED_PROXIES`, que en Compose es la red de Caddy. Si pones otro proxy delante, Caddy no se fía de él y todas las visitas llegarán con su misma IP: los límites de intentos y las listas de IP dejarían de distinguir clientes. Añade `trusted_proxies` con la IP de ese proxy a la configuración global de Caddy. No pongas ahí un rango que no controles, porque cualquiera podría inventarse su IP.

## Copias de seguridad

Hay que guardar dos cosas, **en sitios distintos**:

1. `deploy/secrets` y `deploy/.env`. Una vez, y cuando cambien.
2. La base de datos. A menudo:

```sh
docker compose exec -T postgres pg_dump -U zek_migrator -Fc zek > zek-$(date +%F).dump
```

La copia de la base de datos no permite leer secretos, pero muestra nombres de usuario, de proyectos y de entornos y direcciones IP. Además, quien la tenga puede probar contraseñas sin límite contra ella: una contraseña maestra débil acabaría cayendo. Trátala como confidencial.

Lo borrado dura 30 días en la papelera y después el servidor lo elimina solo, aunque sigue en las copias que hicieras antes. Si un secreto no debe existir en ningún sitio, cámbialo en su origen: borrarlo de Zek no basta.

Valkey no necesita copia. Si se reinicia, todo el mundo vuelve a iniciar sesión.

### Restaurar

En una instalación limpia, con los `secrets` y el `.env` de la original:

```sh
docker compose up -d --wait postgres
docker compose run --rm migrate
docker compose exec -T postgres pg_restore -U zek_migrator -d zek --clean --if-exists --exit-on-error < zek-2026-12-26.dump
docker compose up -d
docker compose run --rm migrate verify-audit-chain
```

Prueba a restaurar de vez en cuando en otro equipo. Las CLI que vieron datos más nuevos que la copia avisarán de que el servidor ha retrocedido. Es lo correcto: una copia antigua y un ataque se ven igual.

Qué pasa si pierdes cada contraseña:

| Archivo | Consecuencia |
| --- | --- |
| `server_secret` | Los códigos TOTP dejan de funcionar. Hay que usar códigos de respaldo o `reset-mfa`. Los secretos no se ven afectados |
| `postgres_password`, `app_db_password` | Se cambian desde el propio contenedor de PostgreSQL |
| `valkey_password` | Pon otra en ese archivo y en `valkey_url`, y reinicia |

## Actualizar

```sh
git pull
docker compose up -d --build
```

Las migraciones se aplican solas antes de arrancar el servidor. Haz antes una copia: no se deshacen solas. Para usar la imagen publicada en lugar de construirla, mira [verificar una versión](verificar.md#imagen).

Actualiza a la vez la CLI de cada persona, la de tu CI/CD y el resto de programas que usen Zek. Si una versión no es compatible con la otra, no trabajan a medias: se detienen y dicen cuál hay que actualizar. La CLI 1.0.0 no funciona con un servidor 1.1.0, ni al revés.

## Auditoría

Cada acción queda en un registro encadenado: cada entrada incluye el resumen de la anterior. Para comprobar que nadie lo tocó desde la base de datos:

```sh
docker compose run --rm migrate verify-audit-chain
```

Muestra el número de entradas y la **cabecera** de cada organización, y termina con error si algo no cuadra. Quien controle por completo la base de datos podría reescribir toda la cadena desde el principio. Para detectarlo, guarda las cabeceras fuera del servidor con regularidad y compáralas: la cabecera antigua tiene que seguir apareciendo en el registro.

Los registros técnicos del servidor (`docker compose logs zek`) anotan ruta, estado, duración e IP. Nunca cuerpos, cookies, tokens ni la parte variable de las direcciones.

## Problemas habituales

**Nadie ha creado el administrador y el token caducó.** `docker compose exec zek /zek-server bootstrap`.

**Alguien perdió su segundo factor.** Primero que use un código de respaldo. Si no le quedan, comprueba quién es por otra vía y ejecuta `docker compose exec zek /zek-server reset-mfa USUARIO`. No da acceso a sus secretos: sigue haciendo falta la contraseña.

**Alguien olvidó la contraseña.** Solo sirve su Recovery Kit, en `/recover`. Si tampoco lo tiene, sus claves se han perdido: elimina la cuenta de la organización, invítale con otro nombre de usuario y apruébale los accesos. Nadie más pierde nada.

**El único administrador perdió la contraseña y el Recovery Kit.** Los datos de los entornos que solo él podía abrir se pierden, salvo que la organización tenga activada la recuperación por quórum. Actívala en cuanto seáis tres: **Organización > Recuperación**. Vuelve a crearla si un custodio deja la empresa.

**«Tu dirección IP no está autorizada».** La lista de la organización no incluye la IP desde la que entras. Otra persona administradora puede cambiarla desde una IP permitida. Si no hay ninguna, vacíala desde la base de datos:

```sh
docker compose exec postgres psql -U zek_migrator zek -c "UPDATE organizations SET ip_allowlist = '{}' WHERE name = 'Mi empresa'"
```

**Las redes de Docker chocan con la tuya.** Cambia `ZEK_SUBNET` en `.env` por un rango libre y ejecuta `docker compose down && docker compose up -d`. Sin `--volumes`, que borra los datos.

## Configuración del servidor

Compose ya la rellena. Las que llevan un secreto admiten también el nombre con `_FILE` y la ruta de un archivo.

| Variable | Por defecto | Qué es |
| --- | --- | --- |
| `ZEK_PUBLIC_URL` | Obligatoria | Dirección pública. `https`, salvo en `localhost` |
| `ZEK_DATABASE_URL` | Obligatoria | PostgreSQL con el rol `zek_app` |
| `ZEK_VALKEY_URL` | Obligatoria | Valkey |
| `ZEK_SERVER_SECRET` | Obligatoria | 32 bytes o más en base64. Cifra los TOTP y genera las sales señuelo |
| `ZEK_TRUSTED_PROXIES` | Vacía | Rangos CIDR de los proxys en los que confiar |
| `ZEK_SESSION_IDLE` | `2h` | Inactividad máxima en la web |
| `ZEK_SESSION_MAX` | `24h` | Vida máxima de una sesión. Cada organización puede acortarla |
| `ZEK_LISTEN_ADDR` | `:8080` | Dirección en la que escucha |
| `ZEK_WEB_DIR` | `/web` | Carpeta de la aplicación web |

`migrate` usa `ZEK_MIGRATOR_DATABASE_URL` y `ZEK_APP_DB_PASSWORD`. El servidor nunca ve esas credenciales.
