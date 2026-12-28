---
title: API
description: Endpoints, permisos, límites y errores de la API HTTP del servidor.
---
La API vive en `https://zek.tuempresa.com/api/v1`. La usan la web y la CLI, y guarda y entrega **bloques cifrados**: no conoce ningún secreto ni ninguna clave que los abra.

> [!NOTE]
> Para usar secretos desde tus programas no llames a la API: usa [`zek run`](/docs/cli/#ejecutar-un-programa) o `zek secrets get`. Quien llame a la API directamente tiene que cifrar y descifrar por su cuenta, según el [protocolo](/docs/criptografia/).

## Reglas comunes

Toda petición a `/api/v1` pasa por lo mismo, en este orden:

1. IP real, registro sin datos sensibles y cabeceras de seguridad.
2. Mismo origen: `Sec-Fetch-Site` o, si falta, `Origin`.
3. Autenticación, según el grupo:
   - **Sesión.** En la web, cookie `__Host-zek_session` y, para todo lo que no sea `GET`, la cabecera `X-CSRF-Token`. En la CLI, `Authorization: Bearer zek_sess_…`. Una sesión de un tipo no vale en el otro.
   - **Service Token.** `Authorization: Bearer zek_st_<id>.<secreto>`, sin la clave.
4. Límite de peticiones y tamaño máximo del cuerpo.
5. En las rutas de una organización: que seas miembro y que cumplas sus políticas (segundo factor, duración de la sesión, lista de IP).
6. Transacción con `app.current_org_id` fijado: PostgreSQL oculta cualquier fila de otra organización.
7. Rol, dentro de esa misma transacción.
8. El cambio y su entrada de auditoría, juntos: o quedan los dos, o ninguno.

El cuerpo es JSON estricto: un campo desconocido es un error. Los bytes van en base64. Un `204` indica que salió bien y no hay nada que devolver. Los errores tienen siempre la misma forma:

```json
{ "error": "stale", "message": "Alguien cambió estos datos mientras trabajabas. Recarga y vuelve a intentarlo." }
```

| Código | Estado | Cuándo |
| --- | --- | --- |
| `invalid` | 400 | Datos con formato incorrecto |
| `unauthorized` | 401 | Sin sesión, o caducada |
| `session_expired` | 401 | Superó el máximo de la organización |
| `csrf` | 403 | No viene de la página de Zek |
| `forbidden` | 403 | El rol no lo permite |
| `key_pending` | 403 | Tienes permiso, pero nadie te ha dado aún la clave |
| `mfa_required`, `ip_blocked` | 403 | Políticas de la organización |
| `not_found` | 404 | No existe **o no puedes saber que existe** |
| `stale` y otros conflictos | 409 | Otra persona cambió algo a la vez |
| `too_large` | 413 | Cuerpo demasiado grande |
| `rate_limited` | 429 | Demasiadas peticiones. El mensaje dice cuánto esperar |

## Endpoints públicos

Todos tienen límite por IP. Los marcados con † anotan los fallos en la auditoría de las organizaciones de la cuenta.

| Método y ruta | Qué hace | Límite |
| --- | --- | --- |
| `GET /status` | Dice si ya hay un administrador | 60/min |
| `POST /auth/bootstrap` | Crea la primera cuenta con el token del servidor | 5 cada 15 min |
| `POST /auth/prelogin` | Sal y parámetros de Argon2id. Inventados y estables si la cuenta no existe | 60/min |
| `POST /auth/login` † | Comprueba el `AuthSecret`. Abre sesión o pide el segundo factor | 20/min por IP, 10/min por cuenta y espera creciente |
| `POST /auth/mfa/totp` † | Código TOTP o de respaldo, cada uno una sola vez | 5 cada 5 min por cuenta, 20 cada 15 min por IP |
| `POST /auth/mfa/passkey/begin`, `/finish` | Passkey como segundo factor | 10 cada 5 min por cuenta |
| `POST /auth/passkey/begin`, `/finish` | Entrar solo con passkey | 20/min |
| `POST /auth/recover/begin`, `/finish` † | Recuperación con el Recovery Kit | 5 cada 15 min |
| `POST /auth/invitations/lookup` | Datos de una invitación | 60 cada 15 min |
| `POST /auth/register` | Crea la cuenta con una invitación | 60 cada 15 min |

Los límites usan una ventana deslizante exacta. Desde el quinto fallo de contraseña seguido, esa cuenta desde esa IP espera 30 segundos, y el doble cada vez, hasta 15 minutos.

## Tu cuenta (sesión)

«Contraseña» indica que hay que enviar otra vez el `AuthSecret`, con un máximo de 10 intentos cada 5 minutos.

| Método y ruta | Contraseña | Auditoría |
| --- | --- | --- |
| `POST /auth/logout` | | `LOGOUT` |
| `GET /me`, `PATCH /me` | | |
| `POST /me/password` | Sí | `PASSWORD_CHANGED` |
| `POST /me/recovery` | Sí | `RECOVERY_KIT_REGENERATED` |
| `POST /me/totp`, `/me/totp/enable` | Al empezar | `MFA_ENABLED` |
| `POST /me/totp/disable` | Sí | `MFA_DISABLED` |
| `GET /me/passkeys` | | |
| `POST /me/passkeys/begin`, `/finish` | Al empezar | `MFA_ENABLED` |
| `PUT /me/passkeys/{id}/keys` | | |
| `POST /me/passkeys/{id}/delete` | Sí | `MFA_DISABLED` |
| `GET /me/sessions` | | |
| `DELETE /me/sessions/{id}`, `POST /me/sessions/revoke-others` | | `SESSION_REVOKED` |
| `GET /me/pins`, `PUT /me/pins` | | |
| `POST /me/invitations/accept` | | `INVITATION_ACCEPTED` |
| `POST /orgs` (administra la instancia) | | `ORG_CREATED` |

Cambiar la contraseña cierra las demás sesiones. Cada sesión nueva estrena identificador: al entrar, tras el segundo factor y tras cambiar la contraseña.

## Organización: `/orgs/{org}`

| Método y ruta | Quién | Auditoría |
| --- | --- | --- |
| `GET /` | Miembro | |
| `PATCH /` | Admin | `ORG_UPDATED` |
| `POST /delete` | Admin y contraseña | `ORG_DELETED` |
| `GET /members` | Admin, o quien administre un proyecto | |
| `PATCH /members/{id}` | Admin | `ORG_MEMBER_ROLE_CHANGED` |
| `DELETE /members/{id}` | Admin | `ORG_MEMBER_REMOVED` |
| `GET /invitations`, `POST`, `DELETE /{id}` | Admin, o quien administre ese proyecto | `INVITATION_CREATED`, `INVITATION_REVOKED` |
| `GET /audit` | Admin, o quien administre ese proyecto | |
| `GET /audit/export` | Admin, o quien administre ese proyecto | `AUDIT_EXPORTED` |
| `GET /recovery`, `/recovery/share` | Miembro. El fragmento, solo el propio | |
| `POST /recovery` | Admin | `QUORUM_CREATED` |
| `POST /recovery/delete` | Admin y contraseña | `QUORUM_DELETED` |
| `POST /recovery/wraps` | Quien tenga la clave del entorno | `QUORUM_COVERAGE_EXTENDED` |
| `POST /recovery/requests` | Admin | `QUORUM_RECOVERY_REQUESTED` |
| `POST /recovery/requests/{id}/approve` | Custodio | `QUORUM_RECOVERY_APPROVED` |
| `GET /recovery/requests/{id}/material` | Quien la pidió, con todas las aprobaciones | `QUORUM_MATERIAL_READ` |
| `POST /recovery/requests/{id}/complete` | Quien la pidió, si sigue siendo admin | `QUORUM_RECOVERY_CLOSED` |
| `DELETE /recovery/requests/{id}` | Quien la pidió, o un admin | `QUORUM_RECOVERY_CLOSED` |

La organización nunca se queda sin administradores: el último no puede irse ni bajar de rol.

## Proyecto: `/orgs/{org}/projects`

| Método y ruta | Quién | Cuerpo | Auditoría |
| --- | --- | --- | --- |
| `GET /` | Miembro: ve los suyos. Admin de la organización: todos | | |
| `POST /` | Miembro de la organización | 1 MiB | `PROJECT_CREATED` |
| `GET /{p}` | Miembro del proyecto | | |
| `PATCH /{p}` | Admin | 1 MiB | `PROJECT_UPDATED` |
| `POST /{p}/delete` | Admin | 1 MiB | `PROJECT_DELETED` |
| `POST /{p}/environments` | Admin | 1 MiB | `ENVIRONMENT_CREATED` |
| `PATCH /{p}/environments/{e}` | Admin | 1 MiB | `ENVIRONMENT_UPDATED` |
| `POST /{p}/environments/{e}/delete` | Admin | 1 MiB | `ENVIRONMENT_DELETED` |
| `GET /{p}/environments/{e}/secrets` | Lectura y clave | | `SECRET_READ` |
| `POST /{p}/environments/{e}/secrets` | Escritura y clave | 8 MiB | `SECRET_CREATED`, `_UPDATED`, `_DELETED` |
| `GET /{p}/environments/{e}/secrets/{s}/versions` | Lectura y clave | | `SECRET_READ` |
| `GET /{p}/environments/{e}/rotation` | Admin y clave | | `SECRET_READ` |
| `POST /{p}/environments/{e}/rotation` | Admin y clave | 64 MiB | `KEY_ROTATED` |
| `GET /{p}/members` | Miembro del proyecto | | |
| `POST /{p}/members` | Admin | 1 MiB | `MEMBER_ADDED` |
| `PATCH /{p}/members/{u}` | Admin | 64 MiB | `MEMBER_UPDATED`, `KEY_ROTATED` |
| `POST /{p}/members/{u}/revoke` | Admin | 64 MiB | `MEMBER_REVOKED`, `KEY_ROTATED` |
| `POST /{p}/wraps` | Admin y clave | 8 MiB | `MEMBER_KEY_APPROVED` |
| `GET /{p}/tokens` | Admin | | |
| `POST /{p}/tokens` | Admin y clave | 1 MiB | `TOKEN_CREATED` |
| `DELETE /{p}/tokens/{t}` | Admin | | `TOKEN_REVOKED` |

### Permisos por rol

| | Admin | Developer | Viewer |
| --- | --- | --- | --- |
| Leer secretos | Todos los entornos | Los concedidos | Los concedidos |
| Escribir secretos | Todos los entornos | Los concedidos con escritura | No |
| Entornos, miembros, tokens, auditoría | Sí | No | No |

Quien administra la organización cuenta como Admin en todos los proyectos. **Tener permiso no basta para leer:** hace falta además que alguien con la clave la haya envuelto para ti.

### Escrituras

- **Secretos.** Hasta 1000 cambios por petición, todos o ninguno. Cada cambio indica la versión que sustituye. Si no es la actual, `stale`.
- **Rotación.** Hay que enviar, vueltas a cifrar, todas las versiones de todos los secretos, y la clave nueva para exactamente quienes la conservan. Se bloquea el entorno mientras se comprueba. Los Service Tokens se anulan, porque el servidor no puede volver a envolver su clave.
- **Revocar.** La petición que quita a alguien trae también la rotación de los entornos que podía leer. Si falta la de alguno, porque quien administra no tiene su clave, el acceso se retira igual, se anulan los tokens que esa persona creó y el entorno queda marcado como pendiente de rotar.

## Service Tokens

| Método y ruta | Permiso | Auditoría |
| --- | --- | --- |
| `GET /token/environment` | Lectura | `SECRET_READ` |
| `POST /token/secrets` | Escritura | `SECRET_CREATED`, `_UPDATED`, `_DELETED` |

120 peticiones por minuto y token, y 300 por IP antes de comprobarlo. Las personas, 600 por minuto.
