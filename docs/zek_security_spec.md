# Informe de Arquitectura y Especificación de Seguridad — Zek

Este documento establece el modelo de seguridad integral de **Zek**. Está diseñado bajo el principio de **defensa en profundidad**, **arquitectura Zero-Knowledge (E2EE)** y **autonomía absoluta** (sin cuentas de Google/terceros, sin envío de correos electrónicos SMTP y sin SMS), permitiendo que una empresa despliegue Zek incluso en una intranet completamente aislada de Internet (*air-gapped*).

---

## 1. Modelo de Confianza y Principios Fundamentales

1.  **Servidor no confiable (*Untrusted Server*):** Se asume que la base de datos, las copias de seguridad y el propio servidor API podrían ser comprometidos algún día. Aun en ese escenario, un atacante **no debe poder leer secretos ni inyectar claves falsas sin ser detectado**.
2.  **Aislamiento criptográfico por entorno:** Si un desarrollador tiene acceso a `dev` pero no a `prod`, **no basta con un control RBAC en el servidor**. Cada entorno tiene su propia clave simétrica (`EnvironmentKey`), garantizando que un usuario sin permiso en `prod` no pueda descifrar esos secretos ni siquiera si accede directamente a la base de datos.
3.  **Cero canales externos inseguros:** Al eliminar correo electrónico, SMS y OAuth de terceros, erradicamos ataques de *SIM Swapping*, secuestro de bandejas de entrada corporativas, fugas de metadatos a proveedores externos y dependencia de terceros.
4.  **Verificación explícita (Zero Trust):** Toda entidad (usuario, navegador, CLI o *Service Token*) se autentica y autoriza en cada petición con privilegios mínimos.

---

## 2. Arquitectura Criptográfica (E2EE)

Todas las primitivas criptográficas se ejecutan con librerías auditadas en **tiempo constante** (sin implementaciones criptográficas propias).

### 2.1. Derivación de Claves y Autenticación sin Exponer la Contraseña
Cuando el usuario introduce su `MasterPassword` y su `username`, el navegador o la CLI ejecutan el siguiente proceso en un **Web Worker** (o hilo local):

1.  El cliente solicita al servidor la sal única del usuario (`client_salt`, $32\text{ bytes}$ aleatorios) y los parámetros de Argon2id almacenados para esa cuenta. *(Si el usuario no existe, el servidor devuelve una sal determinista generada con `HMAC(server_pepper, username)` para evitar la enumeración de usuarios).*
2.  El cliente calcula la semilla maestra mediante **Argon2id**:
    $$\text{MasterSeed} = \text{Argon2id}(\text{MasterPassword},\ \text{client\_salt},\ m=64\text{ MiB},\ t=3,\ p=1)$$
3.  Mediante **HKDF-SHA-256** con separación estricta de dominios (*Domain Separation*), el cliente deriva dos claves independientes:
    *   `MasterKey` = $\text{HKDF}(\text{MasterSeed},\ \text{info}=\text{"zek-v1-master-enc"})$ $\rightarrow$ **Nunca abandona el dispositivo.**
    *   `AuthSecret` = $\text{HKDF}(\text{MasterSeed},\ \text{info}=\text{"zek-v1-server-auth"})$ $\rightarrow$ Se envía al servidor sobre TLS 1.3.
4.  El servidor **nunca guarda `AuthSecret` en claro**: le aplica su propio hash con sal aleatoria del servidor (`server_salt`) usando Argon2id antes de compararlo en tiempo constante (`subtle.ConstantTimeCompare`).

> **Evolución v2 recomendada:** Sustituir el paso 3-4 por el protocolo **OPAQUE (RFC 9807)** (aPAKE), logrando que ni siquiera `AuthSecret` viaje por la red y eliminando ataques de diccionario offline incluso si un atacante captura tráfico TLS descifrado.

### 2.2. Jerarquía de Claves (4 Niveles)

| Nivel | Clave | Algoritmo | Almacenamiento en Servidor | Propósito |
| :--- | :--- | :--- | :--- | :--- |
| **1** | `MasterKey` | $256\text{ bits}$ (HKDF) | **Nunca se almacena** | Cifrar/descifrar la clave privada del usuario. |
| **2** | `UserKeyPair` | **X25519** (cifrado) + **Ed25519** (firma) | Pública en claro; Privada cifrada con `MasterKey` | Intercambio de claves en equipo y firmas de identidad. |
| **3** | `EnvironmentKey` | **AES-256-GCM** ($256\text{ bits}$) | Envuelta (*wrapped*) individualmente para cada miembro autorizado | Cifrar todos los secretos de un entorno específico (`dev`, `prod`, etc.). |
| **4** | `SecretPayload` | **AES-256-GCM** | Ciphertext + Nonce ($96\text{ bits}$) + Tag ($128\text{ bits}$) | Almacenar clave, valor, comentarios y etiquetas cifradas. |

### 2.3. Cifrado Autenticado con AAD (Defensa contra Manipulación del Servidor)
Un error común en aplicaciones E2EE es cifrar solo el texto plano. Si el servidor fuera comprometido, podría copiar el bloque cifrado de una variable de `dev` y pegarlo en `prod`, o restaurar silenciosamente una versión antigua y vulnerable de un secreto (*Rollback Attack*).

Para impedirlo, **Zek** exige pasar **AAD (*Additional Authenticated Data*)** en cada operación AES-256-GCM:
$$\text{AAD} = \text{org\_id} \parallel \text{project\_id} \parallel \text{env\_id} \parallel \text{secret\_id} \parallel \text{version} \parallel \text{key\_version}$$

*   El servidor no puede alterar el contexto ni la versión del secreto sin invalidar la etiqueta de autenticación GCM, provocando un fallo inmediato de descifrado y una alerta de integridad en el cliente.
*   Cada cifrado o actualización genera un **Nonce aleatorio de $96\text{ bits}$** desde un CSPRNG (`crypto.getRandomValues` / `crypto/rand`). Jamás se reutiliza un nonce bajo la misma clave.

### 2.4. Prevención de Inyección de Claves Falsas (Firmas y Fingerprints)
Si un atacante compromete el servidor, podría intentar sustituir la clave pública de *Carlos* por la suya propia para que *Ana* cifre la `EnvironmentKey` para el atacante.

**Mitigaciones obligatorias en Zek:**
1.  **Certificado de Identidad Auto-firmado:** Cada usuario firma su clave pública X25519 con su clave de firma Ed25519 al registrarse.
2.  **Verificación de Huella (*Safety Number / Fingerprint*):** Antes de aprobar el acceso criptográfico de un nuevo miembro a entornos críticos (como `prod`), la UI muestra una huella legible (ej. 6 grupos de 5 dígitos derivados de `SHA-256(public_key || username)`). El administrador puede verificarla verbalmente o por canal interno con el usuario.
3.  **Fijación de Claves (*Trust On First Use — TOFU*):** El cliente firma el registro de membresía cuando envuelve una clave. Si la clave pública de un usuario existente cambia inesperadamente en el servidor, la UI bloquea la operación y dispara una alerta roja crítica.

### 2.5. Revocación y Rotación de Claves (*Post-Compromise Security*)
Cuando se revoca a un miembro del entorno `prod`:
1.  El servidor invalida de inmediato sus permisos RBAC y elimina su fila en `environment_key_wraps`.
2.  El cliente del administrador genera automáticamente una nueva `EnvironmentKey` ($v_{n+1}$).
3.  Re-cifra todos los secretos del entorno en memoria con la nueva clave (usando nuevos nonces y nueva `key_version` en el AAD).
4.  Envuelve la nueva clave únicamente para las claves públicas de los miembros que permanecen activos y sube la transacción atómica al servidor.
5.  Genera una lista de verificación de secretos que el usuario revocado pudo haber leído históricamente para rotarlos en servicios externos (AWS, Stripe, DBs).

---

## 3. Flujos Seguros Sin Correo, Sin SMS y Sin Cuentas Externas

Al prescindir de SMTP, SMS y OAuth de terceros, todos los flujos de ciclo de vida de cuenta se rediseñan para ser **100 % autosuficientes y criptográficamente verificables**.

### 3.1. Bootstrap del Primer Administrador (Evitar Carrera de Registro)
Al desplegar Zek por primera vez en un servidor vacío, nadie debe poder "colarse" y registrarse como administrador antes que el dueño de la infraestructura.
*   El registro público está **deshabilitado por defecto**.
*   Al primer arranque (si la tabla `users` está vacía), el binario de Zek genera un **Token de Bootstrap de un solo uso** ($256\text{ bits}$ de entropía, válido 15 minutos) y lo imprime **únicamente en la salida estándar (`stdout`) del contenedor / logs del servidor** (o mediante comando CLI `zek-server bootstrap`).
*   El administrador usa ese token para crear la cuenta inicial de Organización y generar sus claves locales. Tras usarse, el token se destruye para siempre.

### 3.2. Invitaciones *Out-of-Band* (Sin Envío de Correos)
1.  Un administrador crea una invitación para un rol/proyecto indicando un identificador local (`username` o email interno corporativo).
2.  El servidor genera un **Enlace de Invitación de un solo uso** con un token criptográfico de $256\text{ bits}$ (del cual el servidor solo guarda el hash SHA-256) y una caducidad estricta (por defecto: **24 horas**).
3.  El administrador copia el enlace (o muestra el código QR) y lo entrega al empleado por un canal interno seguro (en persona, chat interno corporativo, ticket interno).
4.  El usuario abre el enlace, elige su `MasterPassword`, genera su par de claves localmente y completa el registro. El token se invalida al instante.
5.  El usuario queda en estado **"Pendiente de aprobación criptográfica"** hasta que un administrador verifique su huella digital y envuelva las `EnvironmentKey` correspondientes.

### 3.3. Autenticación Multifactor (MFA) 100 % Offline
Sin SMS ni códigos por correo, Zek ofrece únicamente los dos métodos más seguros y completamente offline:
*   **Nivel Oro — Passkeys / FIDO2 (WebAuthn):** Llaves físicas (YubiKey) o autenticadores de plataforma (Touch ID, Windows Hello). Inmune al *phishing* por diseño (vinculado criptográficamente al dominio de Zek).
*   **Nivel Estándar — TOTP (RFC 6238):** Código QR generado localmente para apps autenticadoras (Aegis, Ente Auth, 2FAS, Google/Microsoft Authenticator sin nube).
    *   Protección anti-replay: cada código TOTP usado se marca en Valkey durante $90\text{ segundos}$ para impedir su reutilización en la misma ventana de tiempo.
    *   **Códigos de respaldo MFA:** Al activar TOTP, se generan 10 códigos de un solo uso de alta entropía que el usuario descarga; el servidor solo guarda sus hashes Argon2id/SHA-256.

### 3.4. Recuperación de Cuenta Sin Correo ni SMS
Si un usuario olvida su Contraseña Maestra, el servidor **no puede** enviar un enlace de "restablecer contraseña" porque no tiene la clave para descifrar su `PrivateKey`.

**Mecanismo 1 — Recovery Kit Personal (Obligatorio en el registro):**
1.  Al registrarse, el cliente genera una `RecoveryKey` aleatoria de $256\text{ bits}$ (representada en formato legible estilo `ZEK-RK-XXXX-XXXX-...` + código QR).
2.  El cliente cifra una copia adicional de su `PrivateKey` usando esta `RecoveryKey` (AES-256-GCM) y la sube al servidor.
3.  El usuario guarda el *Recovery Kit* en papel (caja fuerte) o gestor de contraseñas personal.
4.  Para recuperar la cuenta (`/recover`), el usuario introduce su `username`, su `RecoveryKey` y una nueva `MasterPassword`. El cliente descifra la `PrivateKey`, la re-cifra con la nueva `MasterKey` y actualiza su `AuthSecret` tras demostrar posesión de la clave privada firmando un desafío (*challenge*) del servidor con su clave Ed25519.

**Mecanismo 2 — Recuperación Corporativa por Quórum (Shamir's Secret Sharing, Opcional):**
Para evitar que una empresa pierda acceso a sus proyectos si un único administrador pierde su contraseña y su Recovery Kit:
*   Las claves de recuperación organizativas pueden dividirse mediante **Shamir's Secret Sharing ($t\text{-de-}n$)** (por ejemplo, se necesitan $3$ de $5$ responsables autorizados).
*   Cada custodio recibe un fragmento cifrado con su propia clave pública. Ningún custodio individual ni el servidor pueden reconstruir la clave por sí solos.

---

## 4. Seguridad del Backend (API en Go) y Sesiones

### 4.1. Gestión de Sesiones
*   **Tokens opacos en Valkey:** Cada sesión genera un identificador aleatorio de $256\text{ bits}$ almacenado en Valkey (solo se guarda su hash SHA-256) vinculado a `user_id`, `ip_hash`, `user_agent_hash`, `created_at` y `expires_at`. Esto permite **revocación instantánea** de cualquier sesión o dispositivo.
*   **Cookies blindadas:**
    *   Nombre con prefijo **`__Host-zek_session`** (obliga al navegador a exigir `Secure`, `Path=/` y prohíbe el atributo `Domain`, previniendo fijación de cookies desde subdominios).
    *   Flags obligatorios: `HttpOnly; Secure; SameSite=Strict`.
*   **Rotación de ID de sesión:** El identificador de sesión se regenera obligatoriamente tras el login, tras superar MFA y tras cambiar la contraseña (*prevención de Session Fixation*).
*   **Ventana deslizante + Expiración absoluta:** Ejemplo: inactividad máxima de $2\text{ horas}$ y vida máxima absoluta de $24\text{ horas}$ (configurable por organización).

### 4.2. Defensa contra CSRF, SSRF, IDOR e Inyecciones
*   **CSRF:** Combinación de `SameSite=Strict` + validación estricta de cabeceras **Fetch Metadata** (`Sec-Fetch-Site: same-origin`) + token CSRF vinculado a la sesión en todos los métodos mutables (`POST`, `PUT`, `PATCH`, `DELETE`).
*   **Inyección SQL:** Uso exclusivo de consultas parametrizadas compiladas con **`sqlc`**. Cero concatenación de strings en SQL.
*   **BOLA / IDOR:** Todo recurso usa **UUIDv7** (no enteros secuenciales predecibles) y cada handler valida pertenencia a `org_id`, `project_id` y `env_id` tanto en la capa de aplicación como mediante **RLS en PostgreSQL**.
*   **Validación estricta de entrada:** Límite estricto de tamaño de payload (`http.MaxBytesReader`, ej. $1\text{ MiB}$ por defecto), decodificación JSON con `DisallowUnknownFields()` y validación de tipos y longitudes máximas.
*   **Sin SSRF:** Al no hacer peticiones salientes arbitrarias (salvo webhooks opcionales futuros), la superficie SSRF es nula. Si se habilitan webhooks de auditoría, deben filtrar rangos IP privados/loopback (`127.0.0.0/8`, `10.0.0.0/8`, `169.254.169.254`, `::1`) **después** de resolver el DNS para evitar *DNS Rebinding*.

### 4.3. Rate Limiting y Protección contra Fuerza Bruta (Valkey)
*   **Login y Desbloqueo:** Límite dual por IP y por `username` usando algoritmo *Token Bucket* / ventana deslizante (ej. 5 intentos por minuto) + **retardo exponencial** (*exponential backoff*) progresivo tras fallos consecutivos.
*   **Endpoints sensibles (`/recover`, `/invite`, `/mfa/verify`):** Límites extremadamente estrictos (ej. 5 intentos cada 15 minutos por IP) con registro automático en `audit_logs`.
*   **API general y CLI:** Límite generoso para CI/CD pero acotado por Service Token para prevenir DoS accidental o malicioso.

### 4.4. Seguridad de Service Tokens (CI/CD Zero-Knowledge)
Para que GitHub Actions o un servidor Docker puedan descifrar secretos sin contraseña de usuario ni exponer la clave al servidor de Zek:
*   Formato del token: `zek_st_<public_id>.<auth_secret>.<wrap_key>`
*   Al crearlo en el navegador, el cliente cifra una copia de la `EnvironmentKey` usando `<wrap_key>` y envía al servidor solo `<public_id>`, `<auth_secret>` (que el servidor hashea antes de guardar) y el bloque cifrado `wrapped_env_key`.
*   **Separación estricta:** Cuando la CLI usa el token, **jamás envía `<wrap_key>` al servidor**. Solo envía `Authorization: Bearer zek_st_<public_id>.<auth_secret>`. El servidor valida el permiso, devuelve los secretos cifrados + `wrapped_env_key`, y la CLI usa `<wrap_key>` en RAM para descifrar todo localmente.
*   Cada Service Token está limitado a **un único entorno**, tiene permisos mínimos (preferentemente `read-only`), **fecha de expiración obligatoria** y soporte opcional para **lista blanca de IPs (CIDR)**.

### 4.5. Higiene de Logs en el Servidor
*   Prohibido registrar cabeceras `Authorization`, `Cookie`, cuerpos de petición (`request body`), `AuthSecret`, tokens de invitación o payloads cifrados.
*   Logs estructurados en JSON con redacción automática de campos sensibles mediante middleware.

---

## 5. Seguridad del Frontend (Navegador / SPA)

En una aplicación E2EE web, **un XSS equivale a un compromiso total de la bóveda activa**. Por tanto, el frontend aplica el máximo endurecimiento posible:

### 5.1. Cabeceras HTTP de Seguridad Obligatorias (Servidas por Caddy/Go)
```http
Content-Security-Policy: default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'; upgrade-insecure-requests;
Strict-Transport-Security: max-age=63072000; includeSubDomains; preload
X-Content-Type-Options: nosniff
Referrer-Policy: no-referrer
Permissions-Policy: camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()
Cross-Origin-Opener-Policy: same-origin
Cross-Origin-Embedder-Policy: require-corp
Cross-Origin-Resource-Policy: same-origin
```
*   *Nota sobre `style-src` con MUI:* Se debe configurar Emotion/MUI para inyectar estilos con un `nonce` criptográfico por petición o compilar CSS estático para evitar `'unsafe-inline'`.
*   *Nota sobre `wasm-unsafe-eval`:* Necesario únicamente para ejecutar el módulo WebAssembly de Argon2id sin habilitar `unsafe-eval` de JavaScript.
*   **Cero activos externos:** Todas las fuentes (Roboto/Inter), iconos y scripts se empaquetan localmente en el build de Vite.

### 5.2. Protección de Claves en Memoria y UI
*   **Web Crypto API no extraíble:** Siempre que sea posible, importar `MasterKey`, `PrivateKey` y `EnvironmentKey` como `CryptoKey` con **`extractable: false`**, impidiendo que código JS pueda serializar los bytes crudos de la clave.
*   **Cero persistencia en el navegador:** Prohibido guardar claves, secretos o tokens en `localStorage`, `sessionStorage`, `IndexedDB` o cookies accesibles por JS.
*   **Auto-Lock por inactividad:** Temporizador activo (por defecto 15 minutos) que purga el store de Zustand, invalida referencias de claves y redirige a `/unlock`.
*   **Auto-limpieza del portapapeles:** Al copiar un secreto, se limpia el portapapeles tras 30 segundos (verificando antes que siga conteniendo el secreto copiado para no borrar otra cosa del usuario).
*   **Aislamiento de formularios:** Uso de `autocomplete="off"`, `spellcheck="false"` y atributos anti-extensión (`data-1p-ignore`, `data-lpignore="true"`) en los campos de secretos para evitar que extensiones del navegador o correctores ortográficos en la nube capturen valores sensibles.
*   **Anti-Clickjacking:** `frame-ancestors 'none'` impide incrustar Zek dentro de un `<iframe>`.

---

## 6. Seguridad de la CLI (`zek`)

La herramienta de terminal en Go maneja secretos en estaciones de trabajo y servidores CI/CD:

1.  **Inyección directa en RAM sin tocar disco:** El comando `zek run --env prod -- <comando>` descifra los secretos en memoria y los pasa al proceso hijo mediante el entorno del proceso (`exec.Cmd.Env`). Nunca escribe archivos `.env` temporales en el sistema de archivos.
2.  **Protección frente a argumentos visibles:** Prohibido aceptar contraseñas o tokens como argumentos de línea de comandos (`--password` o `--token`), ya que quedan expuestos en `ps aux` y en `.bash_history`. Se leen exclusivamente vía entrada interactiva oculta (`term.ReadPassword`), `stdin` o variables de entorno específicas (`ZEK_TOKEN`).
3.  **Almacenamiento seguro de sesión local:** La sesión de la CLI se almacena preferentemente en el **llavero nativo del SO** (macOS Keychain, Windows Credential Manager, Linux `libsecret`/Keyring). En sistemas *headless* sin keyring, se usa un archivo local con permisos estrictos **`0600`** cifrado localmente.
4.  **Desactivación de *Core Dumps*:** Al arrancar, la CLI fija `RLIMIT_CORE = 0` en Linux/macOS para impedir que un fallo del proceso vuelque secretos de la RAM a un archivo de volcado en disco.
5.  **Limpieza explícita de memoria:** Sobrescritura a ceros (`clear(buf)`) de todos los slices `[]byte` que contengan claves o secretos en claro inmediatamente después de usarlos (usando `defer`).
6.  **TLS estricto y Pinning opcional:** Exige TLS 1.3 (mínimo TLS 1.2) con verificación de certificados del sistema; soporte para CA privada corporativa (`--ca-cert`) sin ofrecer nunca banderas inseguras en producción para saltar validación TLS.

---

## 7. Seguridad de Base de Datos (PostgreSQL) y Auditoría Inmutable

### 7.1. Aislamiento y Mínimo Privilegio en PostgreSQL
*   **Row-Level Security (RLS):** Activado en todas las tablas multi-tenant (`projects`, `environments`, `secrets`, `environment_key_wraps`, `audit_logs`). En cada transacción, el backend configura `SET LOCAL app.current_org_id = '...'`, asegurando que una consulta mal escrita jamás pueda cruzar datos entre organizaciones.
*   **Segregación de roles de BD:**
    *   `zek_migrator`: Solo se usa durante migraciones de esquema (`DDL`).
    *   `zek_app`: Rol de ejecución del servidor API. **No tiene permisos `DROP`, `ALTER` ni `TRUNCATE`**.
    *   En la tabla `audit_logs`, `zek_app` solo tiene permisos **`INSERT` y `SELECT`** (jamás `UPDATE` ni `DELETE`).

### 7.2. Audit Logs a Prueba de Manipulación (*Tamper-Evident*)
Para que los registros de auditoría tengan valor forense y sirvan para certificaciones (ISO 27001 / SOC 2):
*   Cada entrada de `audit_logs` calcula un hash encadenado con el registro anterior de la misma organización:
    $$H_i = \text{SHA-256}(H_{i-1} \parallel \text{timestamp}_i \parallel \text{actor\_id}_i \parallel \text{action}_i \parallel \text{resource\_id}_i \parallel \text{metadata}_i)$$
*   Un comando de verificación (`zek-server verify-audit-chain`) puede comprobar en segundos si alguien con acceso directo a PostgreSQL alteró o borró alguna fila histórica del registro.

---

## 8. Seguridad de Infraestructura, Contenedores y Cadena de Suministro

### 8.1. Hardening de Contenedores (Docker Compose)
*   **Imágenes `distroless` o `scratch`:** El contenedor de Zek contiene únicamente el binario estático compilado en Go, los certificados CA y los assets del frontend. **Sin `sh`, sin `bash`, sin `curl`, sin gestores de paquetes.**
*   **Usuario sin privilegios:** Ejecución estricta como usuario no-root (`USER 65532:65532`).
*   **Sistema de archivos de solo lectura:** `read_only: true` en Docker Compose.
*   **Capacidades mínimas:** `cap_drop: ["ALL"]` y `security_opt: ["no-new-privileges:true"]`.
*   **Segmentación de red:** PostgreSQL y Valkey viven en una red Docker interna (`internal: true`) **sin puertos expuestos al host ni acceso a Internet**. Solo el proxy inverso (**Caddy**) expone el puerto `443` (TLS 1.3 automático).

### 8.2. Seguridad de la Cadena de Suministro del Propio Proyecto (DevSecOps)
Para que las empresas confíen en desplegar Zek:
*   **Builds reproducibles y firmados:** Binarios de la CLI e imágenes Docker firmados criptográficamente con **Sigstore / Cosign** y acompañados de un **SBOM** en formato CycloneDX en cada release de GitHub.
*   **Dependencias mínimas y bloqueadas:** `go.sum` verificado, `package-lock.json` estricto con `npm ci --ignore-scripts`, y análisis automatizado en CI con **`govulncheck`**, **CodeQL**, **Trivy** (escaneo de contenedores) y **Gitleaks**.

---

## 9. Modelo de Amenazas (STRIDE) y Matriz de Mitigaciones

| Categoría STRIDE | Escenario de Amenaza en Zek | Mitigación Implementada |
| :--- | :--- | :--- |
| **Spoofing** *(Suplantación)* | Un atacante intenta suplantar a un usuario o a un servidor de Zek. | Doble derivación Argon2id + MFA offline (Passkeys/TOTP) + TLS 1.3 + firmas Ed25519 en claves públicas y verificación de Fingerprints. |
| **Tampering** *(Manipulación)* | Un servidor comprometido intercambia secretos entre entornos o modifica `audit_logs`. | AES-256-GCM con **AAD** (vinculando `org/project/env/secret/version`) + Hash Chaining SHA-256 en `audit_logs` + permisos `INSERT/SELECT` únicamente. |
| **Repudiation** *(Repudio)* | Un empleado borra un secreto en producción y niega haberlo hecho. | Registro inmutable en `audit_logs` con actor, timestamp UTC, IP, recurso y origen (`Web`/`CLI`/`Token`). |
| **Information Disclosure** *(Fuga de info)* | Volcado completo de PostgreSQL, interceptación de tráfico o robo de disco en PC de desarrollador. | Cifrado E2EE Zero-Knowledge, claves separadas por entorno, inyección en RAM en CLI sin archivos `.env`, cookies `__Host-` `HttpOnly`, cero logs sensibles. |
| **Denial of Service** *(Denegación)* | Ataques de fuerza bruta en login o saturación de la API con payloads gigantes. | Rate Limiting multicapa en Valkey + backoff exponencial + `MaxBytesReader` + ejecución de Argon2id en cliente (el coste de CPU recae en el atacante, no en el servidor). |
| **Elevation of Privilege** *(Escalado)* | Un `Developer` intenta leer secretos de `prod` o escapar del contenedor Docker. | Aislamiento criptográfico (`EnvironmentKey` independiente), RBAC + PostgreSQL RLS, contenedores `distroless` `non-root` con `read_only` y `cap_drop: ALL`. |