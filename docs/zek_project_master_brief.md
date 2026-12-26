# ZEK — Documento Maestro del Proyecto (Contexto, Arquitectura y Objetivos)

> **Propósito de este documento:** Este archivo es la **fuente de verdad principal** (*Master Brief*) para el diseño, desarrollo y mantenimiento de **Zek**. Está redactado para proporcionar a cualquier desarrollador o asistente de IA el contexto completo del producto, sus objetivos, sus restricciones innegociables y su hoja de ruta técnica antes de escribir código.

---

## 1. Resumen Ejecutivo

**Zek** es un gestor de secretos y variables de entorno (`.env`) **open source, autoalojable y con arquitectura Zero-Knowledge (E2EE)**, diseñado para equipos de desarrollo y empresas (modelo de despliegue sencillo estilo *n8n*, *Infisical* o *Vaultwarden*).

### El problema que resuelve
Las empresas y equipos técnicos siguen compartiendo credenciales críticas (`DATABASE_URL`, claves de Stripe, llaves de AWS, tokens de API) mediante archivos `.env` por chats, correos o notas sin cifrar, o dependen de SaaS propietarios cerrados en los que deben confiar ciegamente sus secretos.

### La solución: Zek
Zek permite centralizar, versionar, auditar e inyectar secretos en desarrollo y producción garantizando matemáticamente que **el servidor es una caja fuerte ciega**: todo el cifrado y descifrado ocurre localmente en el navegador del usuario o en la CLI (`zek`). Incluso ante un compromiso total del servidor o de la base de datos, los secretos permanecen ilegibles.

---

## 2. Objetivos del Proyecto

### 2.1. Objetivos de Producto y Negocio (B2B / Open Source)
1.  **Adopción empresarial real:** Cualquier empresa debe poder desplegar Zek en su propia infraestructura en menos de 5 minutos mediante `docker compose up`, sin dependencias de servicios externos ni licencias propietarias.
2.  **Experiencia de Desarrollador (DX) de primer nivel:** Sustituir los archivos `.env` en disco por ejecución directa en RAM (`zek run --env dev -- npm run dev`) e integración fluida con pipelines CI/CD mediante *Service Tokens* Zero-Knowledge.
3.  **Valor de portfolio nivel Senior:** Demostrar dominio real en criptografía aplicada, seguridad ofensiva/defensiva (AppSec/DevSecOps), arquitectura backend de alto rendimiento, diseño de sistemas multi-tenant y desarrollo frontend seguro.

### 2.2. Objetivos Técnicos y de Calidad
*   **Seguridad por diseño:** Cumplir un modelo de amenazas STRIDE documentado, con aislamiento criptográfico por entorno, *Row-Level Security (RLS)* en base de datos y contenedores *distroless* sin privilegios.
*   **Rendimiento extremo:** API compilada en Go con latencia de milisegundos, consumo mínimo de RAM y CLI nativa instantánea sin runtimes pesados.
*   **Autonomía total (*Air-Gapped Ready*):** Capacidad de operar en una intranet corporativa sin acceso a Internet ni integraciones de terceros.
*   **Código mantenible y testeable:** Motor criptográfico aislado y cubierto con tests unitarios y vectores de prueba compartidos entre TypeScript (Web) y Go (CLI) para garantizar interoperabilidad exacta.

---

## 3. Restricciones Innegociables (Hard Constraints)

Toda decisión técnica o línea de código generada para Zek **debe respetar estrictamente** estas reglas:

1.  **Zero-Knowledge estricto:** La `MasterPassword`, la `MasterKey`, la `PrivateKey` sin cifrar, las `EnvironmentKeys` sin envolver y los secretos en texto plano **jamás** pueden enviarse al servidor ni escribirse en logs.
2.  **Cero servicios externos de identidad o mensajería:**
    *   **NO** cuentas de Google ni OAuth/SSO de terceros.
    *   **NO** envío de correos electrónicos (sin SMTP).
    *   **NO** envío de SMS.
    *   *Consecuencia:* El primer administrador se crea mediante un token de bootstrap en consola (`stdout`), las invitaciones son enlaces/QR *out-of-band* de un solo uso, el MFA es 100 % offline (Passkeys/WebAuthn y TOTP) y la recuperación de cuentas funciona con *Recovery Kit* local (y opcionalmente *Shamir's Secret Sharing*).
3.  **Frontend SPA puro (sin SSR):** Prohibido usar frameworks con renderizado en servidor (como Next.js) para las vistas de la aplicación. El servidor nunca debe procesar ni renderizar estado de la bóveda.
4.  **Cero persistencia de secretos en el navegador:** Prohibido guardar claves, secretos o tokens en `localStorage`, `sessionStorage` o `IndexedDB`. Todo vive exclusivamente en RAM (Zustand) y se purga al recargar o tras inactividad (*Auto-Lock*).
5.  **Cero activos externos en tiempo de ejecución:** Sin Google Fonts por CDN, sin scripts de analítica, sin trackers. Todo se sirve desde el propio origen bajo una CSP estricta.
6.  **Separación de responsabilidades en UI/UX:** El autor del proyecto se encarga del diseño visual (estética Material Design 3). El código generado por la IA debe enfocarse en la estructura semántica, arquitectura de componentes, lógica funcional, validaciones, estados, accesibilidad y seguridad, manteniendo estilos limpios y fácilmente tematizables con MUI.

---

## 4. Arquitectura Global del Sistema

```text
                       [ Usuario / Equipo ]                  [ Dev / CI-CD ]
                         Navegador (SPA)                      CLI (`zek`)
                       - Web Crypto API                     - Go crypto/*
                       - Argon2id (WASM)                    - Inyección en RAM
                       - Claves solo en RAM                 - Sin archivos .env
                                |                                  |
                                +----------------+-----------------+
                                                 | HTTPS (TLS 1.3)
                                                 v
                                    +-------------------------+
                                    |     Caddy (Proxy)       |
                                    |  TLS 1.3 + Cabeceras    |
                                    |  CSP / HSTS / COOP-COEP |
                                    +------------+------------+
                                                 |
                       Red interna Docker (Sin exposición externa)
                                                 |
                                    +------------v------------+
                                    |   Zek Server (Go API)   |
                                    |  - Chi Router + sqlc    |
                                    |  - Sirve SPA estática   |
                                    |  - Solo maneja Blobs    |
                                    |    cifrados y metadatos |
                                    +-----+-------------+-----+
                                          |             |
                         +----------------+             +----------------+
                         v                                               v
           +---------------------------+                   +---------------------------+
           |     PostgreSQL 17         |                   |         Valkey            |
           |  - Row-Level Security     |                   |  - Sesiones opacas        |
           |  - UUIDv7                 |                   |  - Rate Limiting          |
           |  - Audit Logs encadenados |                   |  - Anti-replay TOTP       |
           +---------------------------+                   +---------------------------+
```

---

## 5. Stack Tecnológico Oficial

| Capa | Tecnología | Rol Principal |
| :--- | :--- | :--- |
| **Backend API** | **Go** (`chi`, `sqlc`, `pgx`) | API REST de alto rendimiento, validación estricta, control RBAC y servido de assets estáticos. |
| **CLI (`zek`)** | **Go** (`cobra`, `keyring`) | Binario estático multiplataforma para desarrollo local (`zek run`) y CI/CD. |
| **Frontend Web** | **React 19 + TypeScript (Strict) + Vite** | SPA pura. Estado de servidor con **TanStack Query**, estado en RAM con **Zustand**, formularios con **React Hook Form + Zod**. |
| **Librería UI Base** | **MUI (Material UI)** | Componentes base de Material Design (el propietario personaliza el diseño visual). |
| **Criptografía** | **Web Crypto API + `hash-wasm`** (Web) / **`crypto/*` + `x/crypto`** (Go) | Argon2id, HKDF-SHA-256, AES-256-GCM (con AAD), X25519 (intercambio), Ed25519 (firmas). |
| **Base de Datos** | **PostgreSQL 17** | Persistencia ACID, RLS multi-tenant, roles segregados (`zek_migrator` vs `zek_app`). |
| **Caché / Seguridad** | **Valkey** | Sesiones opacas (cookies `__Host-`), rate limiting distribuido y protección anti-replay TOTP. |
| **Despliegue** | **Docker Compose + Caddy** | Contenedores `distroless`/`scratch` no-root, `read_only`, red interna aislada. |

---

## 6. Resumen del Modelo Criptográfico y de Identidad

*(El detalle normativo completo reside en `zek_security_spec.md`.)*

1.  **Identificador de usuario:** `username` único (puede ser un handle o formato de correo interno, pero jamás se envía email ni se verifica vía SMTP).
2.  **Derivación de claves (Cliente):**
    *   `MasterSeed` = $\text{Argon2id}(\text{MasterPassword},\ \text{client\_salt},\ m=64\text{ MiB},\ t=3,\ p=1)$ ejecutado en Web Worker.
    *   `MasterKey` = $\text{HKDF}(\text{MasterSeed},\ \text{"zek-v1-master-enc"})$ (nunca sale del cliente).
    *   `AuthSecret` = $\text{HKDF}(\text{MasterSeed},\ \text{"zek-v1-server-auth"})$ (enviado al servidor, que le aplica su propio hash Argon2id con sal).
3.  **Jerarquía de 4 niveles con aislamiento por entorno:**
    *   `MasterKey` $\rightarrow$ cifra la `PrivateKey` del usuario.
    *   `UserKeyPair` (**X25519** + **Ed25519**) $\rightarrow$ envuelve claves para otros miembros y firma identidades.
    *   `EnvironmentKey` (AES-256-GCM de $256\text{ bits}$) $\rightarrow$ **una clave independiente por cada entorno** (`dev`, `staging`, `prod`). Un usuario sin acceso a `prod` jamás recibe esa clave envuelta.
    *   `SecretPayload` (AES-256-GCM + Nonce $96\text{ bits}$ + **AAD** vinculando `org_id || project_id || env_id || secret_id || version || key_version`).
4.  **Verificación y revocación:**
    *   Verificación de huella digital (*Fingerprint*) al aprobar miembros nuevos.
    *   Al revocar un miembro, el cliente del administrador genera `EnvironmentKey` $v_{n+1}$, re-cifra los secretos del entorno y vuelve a envolver la clave solo para los miembros activos.
5.  **Service Tokens Zero-Knowledge (CI/CD):**
    *   Formato: `zek_st_<public_id>.<auth_secret>.<wrap_key>`.
    *   La CLI **nunca** envía `<wrap_key>` al servidor; la usa exclusivamente en RAM para descifrar la `EnvironmentKey` envuelta recibida del servidor.
6.  **Auditoría inmutable (*Tamper-Evident*):**
    *   Tabla `audit_logs` con permisos solo `INSERT`/`SELECT` y encadenamiento criptográfico SHA-256 ($H_i$) por organización.

---

## 7. Hoja de Ruta de Construcción (Roadmap por Fases)

El desarrollo debe ejecutarse de forma incremental, manteniendo un sistema compilable, seguro y probado al cierre de cada fase:

### Fase 0: Cimientos y Entorno Local
*   Estructura de monorepo (`backend/`, `frontend/`, `cli/`, `deploy/`, `docs/`).
*   `docker-compose.dev.yml` (PostgreSQL 17 + Valkey) y `Makefile` unificado.
*   Configuración de linters estrictos (`golangci-lint`, ESLint + TypeScript `strict: true`), migraciones SQL (`goose` o `golang-migrate`) y generación de `sqlc`.

### Fase 1: Identidad Autónoma, Sesiones y Motor Criptográfico
*   **Módulo Crypto compartido/especificado:** Vectores de prueba JSON idénticos que deben pasar tanto en Vitest (TypeScript) como en `go test` (Go) para Argon2id, HKDF, AES-256-GCM con AAD, X25519 y Ed25519.
*   **Bootstrap del primer Admin** vía token en `stdout`.
*   **Registro, Login, Desbloqueo (`/unlock`) y Sesiones opacas** en Valkey con cookie `__Host-zek_session`, CSRF y Rate Limiting.
*   **Recovery Kit** (generación, descarga y flujo completo de `/recover`).

### Fase 2: Núcleo de Proyectos, Entornos y Secretos (MVP Funcional)
*   CRUD de Organizaciones, Proyectos y Entornos con **PostgreSQL RLS** activo.
*   Generación local de `EnvironmentKey` al crear entornos.
*   CRUD de Secretos cifrados E2EE con AAD, etiquetas, comentarios cifrados e historial de versiones con restauración.
*   Importación y exportación local de archivos `.env` (con detección de conflictos).
*   Búsqueda/filtrado en memoria RAM, auto-limpieza de portapapeles y *Auto-Lock*.

### Fase 3: Colaboración en Equipo y Criptografía de Grupo
*   Invitaciones *out-of-band* (enlaces de un solo uso con caducidad y QR).
*   Flujo de aprobación criptográfica de miembros con verificación de *Fingerprint* y *Key Wrapping* de `EnvironmentKey` por entorno.
*   RBAC granular por proyecto y por entorno (`Admin`, `Developer`, `Viewer`).
*   Flujo atómico de **Revocación de miembro + Rotación automática de `EnvironmentKey`** y lista de secretos a rotar externamente.

### Fase 4: CLI (`zek`) y Automatización CI/CD
*   Generación y revocación de *Service Tokens* Zero-Knowledge desde la web (con expiración obligatoria y CIDR opcional).
*   Binario CLI en Go (`zek login`, `zek init`, `zek run --env <slug> -- <cmd>`, `zek secrets list/set/get`).
*   Inyección estricta en memoria RAM (`exec.Cmd.Env`), `RLIMIT_CORE = 0`, limpieza de buffers con `clear()` y almacenamiento de sesión en keyring nativo.
*   Plantillas documentadas para GitHub Actions, GitLab CI y Docker.

### Fase 5: Auditoría Forense, MFA Offline y Hardening de Producción
*   `audit_logs` con hash chaining SHA-256, visor filtrable, exportación CSV/JSON y comando `zek-server verify-audit-chain`.
*   MFA 100 % offline: **TOTP** (con códigos de respaldo y anti-replay en Valkey) y **WebAuthn / Passkeys**.
*   Gestión de sesiones activas y políticas corporativas (MFA obligatorio, expiración de sesión, lista blanca de IPs).
*   Empaquetado de producción: Dockerfile multi-stage `distroless`, `docker-compose.yml` con Caddy (TLS 1.3 + cabeceras CSP/HSTS), `THREAT_MODEL.md`, ADRs y pipeline CI/CD (CodeQL, `govulncheck`, Trivy, Gitleaks).

---

## 8. Estructura del Monorepo

```text
zek/
├── docs/                           # Documentación de arquitectura y decisiones
│   ├── zek_project_master_brief.md # Este documento (Punto de entrada)
│   ├── zek_security_spec.md        # Especificación criptográfica y seguridad
│   ├── zek_frontend_spec.md        # Inventario de rutas, botones y módulos UI
│   ├── zek_tech_stack.md           # Decisiones de stack
│   ├── zek_backend_db_spec.md      # (Por crear) Esquema SQL, RLS y contratos API
│   ├── zek_cli_spec.md             # (Por crear) Comandos y flujos de la CLI
│   ├── crypto-vectors/             # Vectores de prueba JSON compartidos (Web <-> Go)
│   └── adr/                        # Architecture Decision Records
├── backend/                        # API REST en Go
│   ├── cmd/zek-server/             # Punto de entrada y comandos admin (bootstrap, verify-audit)
│   ├── internal/
│   │   ├── config/                 # Configuración validada
│   │   ├── database/               # Migraciones SQL, queries sqlc y middleware RLS
│   │   ├── cache/                  # Cliente Valkey (sesiones, rate limit, anti-replay)
│   │   ├── auth/                   # Login, bootstrap, MFA offline, sesiones
│   │   ├── http/                   # Router Chi, middlewares de seguridad, handlers
│   │   └── domain/                 # Servicios y reglas de negocio (orgs, projects, envs, secrets, audit)
│   └── go.mod
├── cli/                            # Herramienta de terminal `zek` en Go
│   ├── cmd/zek/                    # Comandos Cobra (login, init, run, pull, push)
│   ├── internal/crypto/            # Primitivas criptográficas interoperables con Web
│   ├── internal/client/            # Cliente HTTP TLS estricto
│   ├── internal/keyring/           # Integración con llavero nativo del SO
│   └── go.mod
├── frontend/                       # SPA en React + TypeScript + Vite + MUI
│   ├── src/
│   │   ├── app/                    # Router, Providers, AppShell
│   │   ├── crypto/                 # Motor E2EE aislado (Web Crypto + Argon2 Worker)
│   │   ├── stores/                 # Zustand (RAM-only)
│   │   ├── api/                    # Cliente HTTP + TanStack Query
│   │   ├── features/               # Módulos funcionales (auth, projects, secrets, etc.)
│   │   └── shared/                 # Hooks de seguridad (useAutoLock, useClipboard)
│   └── package.json
├── deploy/                         # Dockerfiles (distroless), Caddyfile, docker-compose.yml
├── Makefile                        # Comandos rápidos (dev, test, lint, sqlc, build)
└── README.md
```

---

## 9. Reglas de Trabajo e Instrucciones para la IA

Al recibir este documento y colaborar en la implementación de **Zek**, la IA deberá seguir obligatoriamente estas directrices:

1.  **Regla de precedencia entre documentos:** En caso de discrepancia menor entre borradores previos (por ejemplo, si `zek_frontend_spec.md` menciona "Email" en formularios o una sola `ProjectKey`), **prevalecen siempre este Documento Maestro y `zek_security_spec.md`**: el identificador es `username` (sin envío de correos), el flujo de invitación es *out-of-band* y la clave simétrica de secretos es por entorno (`EnvironmentKey`).
2.  **Nunca improvisar criptografía:** Utilizar exclusivamente los algoritmos definidos (Argon2id, HKDF-SHA-256, AES-256-GCM con AAD, X25519, Ed25519) mediante librerías estándar auditadas. Toda función criptográfica en TypeScript debe tener su prueba espejo compatible en Go usando los mismos vectores JSON.
3.  **Seguridad por defecto en cada endpoint:** Todo nuevo endpoint del backend debe especificar explícitamente su middleware de autenticación, validación CSRF, comprobación de rol RBAC, activación de transacción RLS (`SET LOCAL app.current_org_id`), límite de tamaño de payload y evento de `audit_logs` correspondiente.
4.  **Trabajo incremental y verificable:** No generar implementaciones monolíticas sin tests. Cada bloque de funcionalidad debe incluir validación estricta de entrada (Zod en frontend, structs estrictos en Go) y pruebas automatizadas de sus casos límite y de seguridad.
5.  **Respetar el diseño del autor:** En el frontend, construir componentes MUI limpios, accesibles y semánticos sin sobre-diseñar estilos *hardcodeados*, permitiendo que el autor aplique su tema personalizado de Material Design 3 con facilidad.
6.  **Documentar decisiones:** Ante cualquier decisión arquitectónica relevante (cambios en esquema, protocolo o librerías), proponer un ADR breve en `docs/adr/`.

---

## 10. Índice de Documentación del Proyecto

*   `zek_project_master_brief.md` — **(Este documento)** Visión global, objetivos, restricciones, roadmap y reglas para la IA.
*   `zek_security_spec.md` — Especificación exhaustiva de criptografía, flujos autónomos sin email/SMS/Google, endurecimiento y modelo STRIDE.
*   `zek_frontend_spec.md` — Arquitectura SPA e inventario completo de las 14 páginas, rutas, botones, enlaces y modales.
*   `zek_tech_stack.md` — Justificación detallada de cada tecnología elegida.
*   *(Pendiente)* `zek_backend_db_spec.md` — Esquema SQL completo de PostgreSQL 17 con políticas RLS, estructura en Valkey y contrato de endpoints de la API REST.
*   *(Pendiente)* `zek_cli_spec.md` — Especificación completa de comandos, flags, formato de configuración local y flujo de inyección en RAM de `zek`.