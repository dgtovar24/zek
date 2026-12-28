# Tecnologías

Con qué está hecho Zek y por qué. El criterio en todos los casos: pocas dependencias, mantenidas y que no obliguen a depender de nadie para funcionar. Las versiones exactas están en `go.mod`, `package-lock.json` y el `Dockerfile`, y se actualizan cada semana con Dependabot.

## Servidor

| Pieza | Para qué | Por qué esta |
| --- | --- | --- |
| Go 1.27 | Lenguaje | Un binario estático sin dependencias, con criptografía y TLS en la biblioteca estándar |
| `chi` | Rutas | Compatible con `net/http`, sin inventar nada encima |
| `pgx` y `sqlc` | PostgreSQL | El SQL se escribe a mano y se convierte en Go con tipos. No hay consultas construidas con texto |
| `goose` | Migraciones | SQL puro dentro del binario |
| `valkey-go` | Valkey | Cliente oficial |
| `go-webauthn` | Passkeys | La implementación de referencia en Go |
| `pquerna/otp` | TOTP | Pequeña y conocida |
| PostgreSQL 17 | Datos | Transacciones y Row-Level Security |
| Valkey 8 | Lo temporal | Caducidad por clave y operaciones atómicas. Licencia libre, a diferencia de versiones recientes de Redis |

Sin ORM, sin marco de inyección de dependencias y sin biblioteca de registro: `log/slog` basta.

## CLI

`cobra` para las órdenes, `go-keyring` para el llavero del sistema y `golang.org/x/{crypto,term,sys,text}`. Nada más. Es un [módulo aparte](adr/0008-cli-independiente.md) del servidor.

## Web

| Pieza | Para qué | Por qué esta |
| --- | --- | --- |
| React 19 y TypeScript estricto | Interfaz | |
| Vite | Compilación | Un solo paso y todo queda en archivos propios |
| MUI 9 y Emotion | Componentes | Base de Material Design fácil de personalizar con un tema. Emotion admite `nonce`, imprescindible para la [CSP](adr/0007-csp-estricta.md) |
| React Router | Navegación | |
| TanStack Query | Datos del servidor | Caché e invalidación. Solo en memoria |
| Zustand | Bóveda abierta | Estado mínimo que se puede borrar de golpe |
| React Hook Form y Zod | Formularios | |
| Web Crypto | HKDF, AES-GCM, X25519, Ed25519 | La implementación del navegador, con claves no extraíbles |
| `hash-wasm` | Argon2id | Web Crypto no lo tiene. Corre en un Worker para no congelar la página |
| `shamir-secret-sharing` | Quórum | Sin dependencias y auditada |
| `zxcvbn-ts` | Fuerza de la contraseña | Se calcula en el navegador, con diccionario en español |
| `qrcode-generator` | Códigos QR | Se dibujan en el navegador: ni el enlace ni la clave salen de él |
| Roboto Flex y Roboto Mono | Tipografía | Empaquetadas, sin Google Fonts |

Hace falta un navegador con X25519 y Ed25519 en Web Crypto: Chrome y Edge 137, Firefox 130 o Safari 17, o posteriores.

El aspecto parte del [design system](design/zek-design-system.html) y se concentra en el tema. Las pantallas usan sus roles, no colores sueltos, así que se puede cambiar la imagen sin tocarlas.

## App de escritorio

Electron, sin más dependencias en lo que se instala: el código de `desktop/src` se ejecuta tal cual, sin compilar. Por qué Electron y no Tauri: [decisión 0011](adr/0011-app-de-escritorio.md). `@electron/packager`, `@electron/fuses` y `rcodesign` solo intervienen al empaquetar.

## Despliegue

| Pieza | Por qué |
| --- | --- |
| Distroless estática | Sin shell ni gestor de paquetes. Unos 34 MB con la web incluida |
| Caddy 2 | Certificados automáticos, públicos o internos, con cinco líneas de configuración |
| Docker Compose | Un equipo pequeño no necesita Kubernetes |

## Pruebas y calidad

| Pieza | Qué cubre |
| --- | --- |
| `go test` con PostgreSQL y Valkey de verdad | Permisos, RLS, rotación, auditoría y límites. Cada prueba crea su propia base de datos |
| Vitest | Criptografía y `.env` contra los vectores compartidos |
| Playwright y axe | Recorridos completos con navegador y CLI contra la imagen de producción, y WCAG 2.2 AA. Fallan si algún secreto sale del navegador en claro o si se contacta con otro origen |
| `golangci-lint`, ESLint, `tsc` | Análisis estático |
| `govulncheck`, `npm audit`, Trivy, Gitleaks, CodeQL | Vulnerabilidades y secretos olvidados |
