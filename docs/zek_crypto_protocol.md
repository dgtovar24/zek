# Protocolo criptográfico v1

Describe byte a byte lo que hacen la web (`frontend/src/crypto`) y la CLI (`cli/internal/crypto`). Las dos comprueban los mismos [vectores](crypto-vectors/v1.json): un cambio en una que no esté en la otra rompe las pruebas.

Solo se usan primitivas conocidas y sus implementaciones habituales: Web Crypto y `hash-wasm` (Argon2id) en el navegador; la biblioteca estándar y `golang.org/x/crypto` en Go; `shamir-secret-sharing`, auditada, para el quórum.

## Convenciones

- `a ‖ b` es concatenación. Los UUID son sus 16 bytes; los enteros, `u32` en big-endian; el texto, UTF-8.
- `ctx(dominio, campos…)` = `dominio ‖ 0x00 ‖ campos…`. Todo AAD y todo mensaje firmado empieza así, de modo que un bloque hecho para un uso no vale en otro.
- `HKDF(clave, sal, info)` es HKDF-SHA-256 con salida de 32 bytes. Sin sal, 32 bytes a cero.
- `Seal(k, texto, aad)` = `nonce ‖ cifrado ‖ etiqueta` con AES-256-GCM. El nonce son 12 bytes aleatorios nuevos en cada cifrado.

## De la contraseña a las claves

```text
semilla    = Argon2id(NFKC(contraseña), client_salt, m = 64 MiB, t = 3, p = 1, 32 bytes)
MasterKey  = HKDF(semilla, —, "zek-v1-master-enc")     nunca sale del dispositivo
AuthSecret = HKDF(semilla, —, "zek-v1-server-auth")    demuestra al servidor quién eres
```

Los parámetros los guarda el servidor, así que el cliente rechaza cualquiera por debajo de 64 MiB y 3 vueltas, o por encima de 1 GiB, 20 vueltas u 8 hilos. El servidor guarda `Argon2id(AuthSecret, sal propia)`.

## Identidad

Cada persona tiene un par X25519 para recibir claves y un par Ed25519 para firmar. En total, 64 bytes privados: `x25519 ‖ semilla ed25519`.

| Copia cifrada | Clave | AAD |
| --- | --- | --- |
| `wrapped_keys` | `MasterKey` | `ctx("zek-v1-user-keys", username)` |
| `recovery_keys` | `HKDF(RecoveryKey, —, "zek-v1-recovery-enc")` | `ctx("zek-v1-recovery-keys", username)` |
| `prf_keys`, una por passkey | `HKDF(salida PRF, —, "zek-v1-passkey-enc")` | `ctx("zek-v1-passkey-keys", username)` |

Las claves públicas propias se calculan siempre a partir de las privadas, nunca se leen del servidor.

- **Certificado de identidad:** firma de `ctx("zek-v1-identity", enc, sign, username)` con la propia clave Ed25519.
- **Huella:** `SHA-256(enc ‖ sign ‖ username)`. De los 30 primeros bytes salen seis grupos: cada 5 bytes, como entero, módulo 100 000.
- **Huella fijada:** al confirmar la identidad de otra persona se firma `ctx("zek-v1-pin", mi_id, su_id, enc, sign, verificada)`. Lo guarda el servidor, pero no puede cambiarlo sin romper la firma.

## Sobres

Para cifrar algo a una clave pública se usa un par X25519 efímero:

```text
compartido = X25519(efímera_privada, destinatario)          se rechazan los puntos de orden bajo
k          = HKDF(compartido, efímera_pública ‖ destinatario, info)
sobre      = (efímera_pública, Seal(k, texto, aad))
```

## Claves de entorno

Cada entorno tiene una `EnvironmentKey` aleatoria de 32 bytes, con número de versión. Para dar acceso a alguien:

```text
aad   = ctx("zek-v1-env-wrap", org, proyecto, entorno, persona, key_version)
sobre = sobre(clave pública de la persona, EnvironmentKey, info = "zek-v1-key-wrap", aad)
firma = Ed25519(quien da acceso, aad ‖ clave pública de la persona ‖ efímera ‖ cifrado)
```

Antes de abrir un sobre se comprueba la firma y que la huella de quien firma sea una fijada. Si es la primera vez que aparece, la persona tiene que confirmarla.

## Secretos

El texto es JSON: `{"key", "value", "tags", "comment"}` y, si la tiene, `"renew_at"`, la fecha de renovación como `AAAA-MM-DD`. El servidor no conoce ni los nombres.

```text
aad = ctx("zek-v1-secret", org, proyecto, entorno, secreto, version, key_version)
```

El identificador lo genera el cliente (UUIDv7) porque forma parte del AAD. Un bloque copiado a otro entorno, a otro secreto o a otra versión no se abre.

El AAD no impide que el servidor devuelva una versión antigua **diciendo que es antigua**. Para eso, cada cliente recuerda la versión más alta que ha visto: la web mientras la pestaña está abierta, la CLI en disco y el operador de Kubernetes mientras está en marcha.

### Referencias

`${{NOMBRE}}` dentro de un valor se sustituye por el valor de otro secreto del mismo entorno, también si ese tiene a su vez referencias. `$${{NOMBRE}}` es el texto literal `${{NOMBRE}}`. Un nombre que no existe, un ciclo o un resultado de más de 1 MiB son errores, nunca un valor a medias.

Lo que se cifra es el valor sin resolver, así que la sustitución la hace siempre el cliente. La web y la CLI comprueban los mismos [casos](ref-vectors.json).

## Valores personales

Lo que una persona cambia solo para ella en un entorno. Va todo en un único bloque, de modo que el servidor no sabe cuántos valores son ni cómo se llaman:

```text
texto = {"values": {NOMBRE: valor, …}}
aad   = ctx("zek-v1-personal", org, proyecto, entorno, persona, version)
sobre = sobre(mi clave pública, texto, info = "zek-v1-personal", aad)
firma = Ed25519(yo, aad ‖ efímera ‖ cifrado)
```

La firma hace falta porque un sobre lo puede crear cualquiera que conozca la clave pública, también el servidor. El cliente recuerda la versión más alta que ha visto, incluida la 0 (no tener ninguno). No dependen de la clave del entorno, así que rotarla no los afecta.

## Propuestas

En un entorno que exige aprobación, quien propone un cambio cifra los secretos como siempre, con la versión que tendrán si se acepta. El motivo va aparte:

```text
Seal(EnvironmentKey, motivo, ctx("zek-v1-change-note", org, proyecto, entorno, propuesta, key_version))
```

Que haga falta otra persona lo exige el servidor, no la criptografía: ver el [ADR 0013](adr/0013-aprobaciones.md).

## Service Tokens

`zek_st_<public_id>.<auth_secret>.<wrap_key>`. El cliente genera las tres partes. Al crear el token, el servidor recibe `public_id`, el SHA-256 de `auth_secret` y:

```text
Seal(wrap_key, EnvironmentKey, ctx("zek-v1-token-wrap", org, proyecto, entorno, key_version, public_id))
```

Aquí `key_version` es la versión de la clave en ese momento. La API la devuelve como `wrap_key_version`.

Basta SHA-256 porque `auth_secret` son 32 bytes aleatorios: no hay diccionario que probar.

### Seguir valiendo tras una rotación

Quien rota no conoce `wrap_key`, así que el token tiene también un par X25519 que sale de ella:

```text
privada = HKDF(wrap_key, —, "zek-v1-token-x25519")
firma   = Ed25519(quien crea el token, ctx("zek-v1-token-key", org, proyecto, entorno, pública, public_id))
```

Al rotar se comprueba esa firma, y que la huella de quien la hizo sea una fijada, antes de dejar un **enlace** de la clave anterior a la nueva:

```text
k      = HKDF(X25519(efímera_privada, pública) ‖ clave anterior, efímera_pública ‖ pública, "zek-v1-token-link")
enlace = (efímera_pública, Seal(k, clave nueva, ctx("zek-v1-token-link", org, proyecto, entorno, key_version nueva, public_id)))
```

El token abre la clave con la que se creó y sigue los enlaces de uno en uno. Se detiene con error si falta alguno o si el último no llega a la versión actual. Como `k` incluye la clave anterior, el servidor, que nunca la ha tenido, no puede fabricar un enlace hacia una clave suya.

Los tokens sin clave pública, o con una firma que no se puede comprobar, se anulan en esa rotación.

## Recovery Kit

La `RecoveryKey` son 32 bytes aleatorios. Se escribe `ZEK-RK-XXXX-…` en Base32, con 4 caracteres finales de comprobación tomados de `SHA-256(ctx("zek-v1-recovery-checksum", clave))`.

Para recuperar la cuenta, el servidor envía un reto y el cliente firma `ctx("zek-v1-recover", reto, SHA-256(credenciales nuevas))`. La firma queda atada a esas credenciales: nadie puede cambiarlas por el camino.

## Recuperación por quórum

1. Se genera un par X25519 de recuperación y su clave privada se divide con Shamir en *n* fragmentos, de los que hacen falta *t*.
2. Cada fragmento va en un sobre para su custodio, con AAD `ctx("zek-v1-recovery-share", org, quórum, custodio)`.
3. Quien lo crea firma `ctx("zek-v1-org-recovery", org, quórum, clave pública, t)`. Los demás comprueban esa firma y su huella antes de cifrar nada para el quórum.
4. Cada `EnvironmentKey` se envuelve para la clave de recuperación, con AAD `ctx("zek-v1-recovery-env", org, quórum, proyecto, entorno, key_version)`.
5. Ante una solicitud, cada custodio abre su fragmento y lo vuelve a cifrar para quien la hizo, con AAD `ctx("zek-v1-recovery-release", org, solicitud, solicitante)`.
6. Con *t* fragmentos, el solicitante reconstruye la clave en su equipo, comprueba que corresponde a la pública firmada y abre los entornos.

## Rotación

Rotar es crear una `EnvironmentKey` nueva con `key_version + 1`, volver a cifrar todas las versiones de todos los secretos, también los de la papelera, con nonces nuevos, envolverla para quienes siguen teniendo acceso y dejar un enlace para cada Service Token que se conserva. Se envía en una sola transacción: el servidor la rechaza si falta algún secreto, alguna persona o algún token, o si algo cambió mientras tanto. Las propuestas abiertas se descartan, porque iban cifradas con la clave anterior.

## Cambiar el protocolo

Los dominios llevan `v1`. Cualquier cambio en estos formatos exige dominios nuevos, vectores nuevos (`make vectors`) y un [ADR](adr/). Los datos existentes se migran en el cliente, porque el servidor no puede.
