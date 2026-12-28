---
title: Criptografía
description: Algoritmos, claves y formatos del protocolo v1, para quien quiera revisarlos.
---
Esta página es para quien quiera revisar cómo cifra Zek. Para usarlo no hace falta leerla.

| Algoritmo | Para qué |
| --- | --- |
| Argon2id, 64 MiB y 3 vueltas | Convertir la contraseña maestra en claves |
| AES-256-GCM | Cifrar los secretos y las claves |
| X25519 | Entregar la clave de un entorno a cada persona |
| Ed25519 | Firmar quién dio acceso a quién |
| HKDF-SHA-256 | Separar claves según su uso |
| Shamir | Repartir la recuperación por quórum |

Zek no inventa algoritmos. Usa Web Crypto y `hash-wasm` en el navegador, la biblioteca estándar y `golang.org/x/crypto` en la CLI, y `shamir-secret-sharing` para el quórum. La web y la CLI comprueban los mismos vectores de prueba.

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

El texto es JSON: `{"key", "value", "tags", "comment"}`. El servidor no conoce ni los nombres.

```text
aad = ctx("zek-v1-secret", org, proyecto, entorno, secreto, version, key_version)
```

El identificador lo genera el cliente (UUIDv7) porque forma parte del AAD. Un bloque copiado a otro entorno, a otro secreto o a otra versión no se abre.

El AAD no impide que el servidor devuelva una versión antigua **diciendo que es antigua**. Para eso, cada cliente recuerda la versión más alta que ha visto: la web mientras la pestaña está abierta, la CLI en disco.

## Service Tokens

`zek_st_<public_id>.<auth_secret>.<wrap_key>`. El cliente genera las tres partes. Al crear el token, el servidor recibe `public_id`, el SHA-256 de `auth_secret` y:

```text
Seal(wrap_key, EnvironmentKey, ctx("zek-v1-token-wrap", org, proyecto, entorno, key_version, public_id))
```

Basta SHA-256 porque `auth_secret` son 32 bytes aleatorios: no hay diccionario que probar.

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

Rotar es crear una `EnvironmentKey` nueva con `key_version + 1`, volver a cifrar todas las versiones de todos los secretos con nonces nuevos y envolverla para quienes siguen teniendo acceso. Se envía en una sola transacción: el servidor la rechaza si falta algún secreto o alguna persona, o si algo cambió mientras tanto.
