# API y base de datos

El servidor guarda bloques cifrados, decide quién puede pedir cada uno y anota lo que pasa. No conoce ningún secreto ni ninguna clave que los abra. La definición exacta del esquema está en `backend/internal/database/migrations` y la de cada endpoint, en `backend/internal/http`.

## Reglas comunes

Toda petición a `/api/v1` pasa por lo mismo, en este orden:

1. IP real, registro sin datos sensibles y cabeceras de seguridad.
2. Mismo origen: `Sec-Fetch-Site` o, si falta, `Origin`.
3. Versión: toda respuesta lleva la de la API en `X-Zek-Api`. A una CLI que envía una anterior, o ninguna, no se la atiende.
4. Autenticación, según el grupo:
   - **Sesión.** En la web, cookie `__Host-zek_session` y, para todo lo que no sea `GET`, la cabecera `X-CSRF-Token`. En la CLI, `Authorization: Bearer zek_sess_…`. Una sesión de un tipo no vale en el otro.
   - **Service Token.** `Authorization: Bearer zek_st_<id>.<secreto>`, sin la clave.
5. Límite de peticiones y tamaño máximo del cuerpo.
6. En las rutas de una organización: que seas miembro y que cumplas sus políticas (segundo factor, duración de la sesión, lista de IP).
7. Transacción con `app.current_org_id` fijado: PostgreSQL oculta cualquier fila de otra organización.
8. Rol, dentro de esa misma transacción.
9. El cambio y su entrada de auditoría, juntos: o quedan los dos, o ninguno.

El cuerpo es JSON estricto: un campo desconocido es un error. Los bytes van en base64. Un `204` indica que salió bien y no hay nada que devolver. Los errores tienen siempre la misma forma:

```json
{ "error": "stale", "message": "Alguien cambió estos datos mientras trabajabas. Recarga y vuelve a intentarlo." }
```

| Código | Estado | Cuándo |
| --- | --- | --- |
| `invalid` | 400 | Datos con formato incorrecto |
| `client_outdated` | 400 | La CLI es más antigua que el servidor |
| `unauthorized` | 401 | Sin sesión, o caducada |
| `session_expired` | 401 | Superó el máximo de la organización |
| `csrf` | 403 | No viene de la página de Zek |
| `forbidden` | 403 | El rol no lo permite |
| `key_pending` | 403 | Tienes permiso, pero nadie te ha dado aún la clave |
| `mfa_required`, `ip_blocked` | 403 | Políticas de la organización |
| `not_found` | 404 | No existe **o no puedes saber que existe** |
| `stale` y otros conflictos | 409 | Otra persona cambió algo a la vez |
| `approval_required` | 409 | El entorno exige aprobación: hay que enviar una propuesta |
| `no_approval` | 409 | Se envió una propuesta a un entorno que no la exige |
| `needs_two` | 409 | Para exigir aprobación hacen falta dos personas que puedan escribir y tengan la clave |
| `self` | 409 | Nadie aprueba su propia propuesta ni se retira su propio acceso |
| `too_many` | 409 | Ya hay 50 propuestas abiertas en el entorno |
| `too_large` | 413 | Cuerpo demasiado grande |
| `rate_limited` | 429 | Demasiadas peticiones. El mensaje dice cuánto esperar |

## Endpoints públicos

Todos tienen límite por IP. Los marcados con † anotan los fallos en la auditoría de las organizaciones de la cuenta.

| Método y ruta | Qué hace | Límite |
| --- | --- | --- |
| `GET /status` | Dice si ya hay un administrador (`initialized`) y la versión de la API (`api`) | 60/min |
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
| `POST /{p}/environments/{e}/secrets` | Escritura y clave | 8 MiB | `SECRET_CREATED`, `_UPDATED`, `_DELETED`, `_RESTORED` |
| `GET /{p}/environments/{e}/secrets/{s}/versions` | Lectura y clave | | `SECRET_READ` |
| `GET /{p}/environments/{e}/trash` | Lectura y clave | | `SECRET_READ` |
| `POST /{p}/environments/{e}/trash/purge` | Admin | 1 MiB | `SECRET_PURGED` |
| `GET /{p}/environments/{e}/personal` | Lectura y clave. Solo los propios | | |
| `PUT /{p}/environments/{e}/personal` | Lectura y clave. Solo los propios | 1 MiB | `PERSONAL_VALUES_UPDATED` |
| `GET /{p}/environments/{e}/changes` | Lectura y clave | | `SECRET_READ` |
| `POST /{p}/environments/{e}/changes` | Escritura y clave | 8 MiB | `CHANGE_PROPOSED` |
| `POST /{p}/environments/{e}/changes/{c}/approve` | Escritura y clave, y no ser quien la propuso | 1 MiB | `CHANGE_APPROVED` y la de cada secreto |
| `POST /{p}/environments/{e}/changes/{c}/close` | Quien la propuso, o cualquiera con escritura | 1 MiB | `CHANGE_WITHDRAWN` o `CHANGE_REJECTED` |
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

### Roles

| | Admin | Developer | Viewer |
| --- | --- | --- | --- |
| Leer secretos | Todos los entornos | Los concedidos | Los concedidos |
| Escribir secretos | Todos los entornos | Los concedidos con escritura | No |
| Entornos, miembros, tokens, auditoría | Sí | No | No |

Quien administra la organización cuenta como Admin en todos los proyectos. **Tener permiso no basta para leer:** hace falta además que alguien con la clave la haya envuelto para ti.

### Escrituras

- **Secretos.** Hasta 1000 cambios por petición, todos o ninguno. Cada cambio indica la versión que sustituye. Si no es la actual, `stale`.
- **Papelera.** `delete` no destruye nada: aparta el secreto con su historial durante 30 días, y `restore` lo devuelve. Pasado ese plazo lo borra el servidor, que lo comprueba cada hora. `purge` lo hace al momento.
- **Aprobación.** Con `require_approval`, nadie escribe directamente en el entorno, tampoco quien lo administra ni un Service Token. Una propuesta es `{id, note, batch}`, con el mismo lote que se habría enviado. Al aprobarla se aplica entera, a nombre de quien la propuso, o falla con `stale` si algún secreto cambió mientras tanto. Si el entorno está protegido, su nombre lo escribe quien aprueba.
- **Valores personales.** Un bloque por persona y entorno, de hasta 256 KiB. Desaparecen al salir del proyecto.
- **Rotación.** Hay que enviar, vueltas a cifrar, todas las versiones de todos los secretos, papelera incluida, y la clave nueva para exactamente quienes la conservan. Se bloquea el entorno mientras se comprueba. Cada Service Token vigente tiene que traer su enlace a la clave nueva (`tokens`) o figurar entre los que se anulan (`revoke_tokens`). Las propuestas abiertas se descartan.
- **Revocar.** La petición que quita a alguien trae también la rotación de los entornos que podía leer, y los tokens que esa persona creó se anulan siempre. Si falta la de alguno, porque quien administra no tiene su clave, el acceso se retira igual y el entorno queda marcado como pendiente de rotar.

## Service Tokens

| Método y ruta | Permiso | Auditoría |
| --- | --- | --- |
| `GET /token/environment` | Lectura | `SECRET_READ` |
| `POST /token/secrets` | Escritura | `SECRET_CREATED`, `_UPDATED`, `_DELETED`, `_RESTORED` |

`GET /token/environment` devuelve la clave tal como se envolvió al crear el token (`wrapped_key`, `wrap_key_version`) y un enlace por cada rotación posterior (`key_links`). Cómo se abren está en el [protocolo](zek_crypto_protocol.md#seguir-valiendo-tras-una-rotación). `require_approval` avisa de que el token no podrá escribir.

`GET /token/environment` devuelve un `ETag`. Si el cliente lo envía en `If-None-Match` y nada ha cambiado, la respuesta es un `304` vacío y no se anota ninguna lectura, porque no se ha entregado nada.

120 peticiones por minuto y token, y 300 por IP antes de comprobarlo. Las personas, 600 por minuto.

## Base de datos

### Roles

| Rol | Quién lo usa | Qué puede |
| --- | --- | --- |
| `zek_migrator` | Solo `zek-server migrate` y `verify-audit-chain` | Todo |
| `zek_app` | El servidor | Leer y escribir filas. Ni `DROP`, ni `ALTER`, ni `TRUNCATE`. En `audit_logs`, solo `SELECT` e `INSERT` |

### Aislamiento

Todas las tablas con `org_id` tienen Row-Level Security: la política compara la fila con `app.current_org_id`, que se fija al abrir cada transacción y desaparece al cerrarla. Sin ese valor no se ve nada. Hay cuatro excepciones, solo de lectura, para cuando todavía no se sabe la organización: tus propias membresías, tus organizaciones, la invitación cuyo resumen presentas y el Service Token cuyo identificador presentas.

Además, las claves foráneas incluyen `org_id` y `project_id`, de modo que un secreto no puede apuntar a un entorno de otro proyecto ni por error.

`users`, sus passkeys, sus códigos de respaldo y sus huellas no pertenecen a una organización y no tienen RLS.

### Tablas

| Tabla | Contenido |
| --- | --- |
| `users` | Cuenta, claves públicas, copias cifradas de las privadas, resumen del `AuthSecret` |
| `totp_backup_codes`, `webauthn_credentials` | Segundo factor |
| `identity_pins` | Huellas confirmadas, firmadas por su dueño |
| `organizations`, `org_members` | Organización, políticas y roles |
| `projects`, `environments` | Estructura y `key_version` de cada entorno |
| `project_members`, `environment_permissions` | Rol y permisos por entorno |
| `environment_key_wraps` | La clave de cada entorno, envuelta para cada persona y firmada |
| `secrets`, `secret_versions` | Bloques cifrados, con autor y fecha. La papelera es `deleted_at` |
| `personal_values` | Un bloque cifrado por persona y entorno |
| `change_requests` | Propuestas abiertas. Al resolverse se borran |
| `service_tokens`, `invitations` | Resúmenes, nunca el token |
| `service_token_links` | Un enlace por token y rotación |
| `org_recovery*` | Quórum: clave pública, fragmentos, copias, solicitudes y aprobaciones |
| `audit_logs`, `audit_heads` | Registro encadenado y su última entrada |

### Auditoría

```text
H₀ = SHA-256("zek-v1-audit-genesis" ‖ 0x00 ‖ org)
Hᵢ = SHA-256(Hᵢ₋₁, seq, id, org, fecha, actor, acción, recurso, proyecto, entorno, IP, origen, navegador, metadatos)
```

Cada campo va precedido de su longitud en 8 bytes: mover un carácter de un campo a otro también cambia el resultado. Los metadatos se guardan como `json` y no como `jsonb`, porque el resumen cubre sus bytes exactos. `audit_heads` serializa las escrituras de cada organización y permite detectar que se borró el final.

## Valkey

Todo caduca solo: sesiones (con el resumen SHA-256 del token como clave), contadores de límites, retos de passkeys y de recuperación, entradas a medias y códigos TOTP ya usados. Usa `noeviction`: si se llena, Zek deja de aceptar entradas en lugar de olvidar que un código ya se usó.
