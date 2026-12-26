# Informe de Especificación del Frontend — Zek

Este documento define la arquitectura técnica, las librerías, la estructura de navegación y el inventario completo de páginas, rutas, botones, enlaces y modales del frontend de **Zek**. Se centra estrictamente en la **funcionalidad, seguridad y arquitectura de información**, dejando libre la capa de diseño visual.

---

## 1. Stack Tecnológico del Frontend

El frontend será una **SPA (Single Page Application) pura**, compilada como archivos estáticos para garantizar físicamente que ningún dato sensible pase por un servidor de renderizado (sin SSR).

| Área | Tecnología | Propósito y justificación |
| :--- | :--- | :--- |
| **Core** | **React 19 + TypeScript (Strict)** | Tipado fuerte imprescindible para manejar payloads cifrados, claves y permisos sin errores en tiempo de ejecución. |
| **Build Tool** | **Vite** | Compilación ultrarrápida, *tree-shaking* agresivo y soporte nativo para Web Workers y WASM. |
| **Componentes Base** | **MUI (Material UI)** | Base de componentes accesibles (ARIA), tablas, diálogos, menús y sistema de Material Design. |
| **Enrutamiento** | **React Router v7** (o TanStack Router) | Rutas anidadas, carga diferida (*lazy loading*) y guardas de seguridad (`AuthGuard` y `VaultUnlockedGuard`). |
| **Estado del Servidor** | **TanStack Query** | Caché de peticiones a la API, invalidación automática, reintentos y estados de carga/error. |
| **Estado en Memoria (RAM)** | **Zustand** | Almacena la `MasterKey`, la `PrivateKey` descifrada y las `ProjectKeys` activas **exclusivamente en RAM** (sin persistencia en `localStorage` ni `sessionStorage`). |
| **Criptografía** | **Web Crypto API + `hash-wasm`** | AES-256-GCM y X25519/RSA-OAEP nativos del navegador + Argon2id en WebAssembly dentro de un **Web Worker** para no bloquear la UI. |
| **Formularios y Validación** | **React Hook Form + Zod** | Validación estricta de esquemas en cliente (formato de claves `.env`, complejidad de contraseñas, tokens). |
| **Testing** | **Vitest + Playwright** | Tests unitarios del motor criptográfico y tests E2E de flujos completos (registro, cifrado, revocación). |

### Reglas de Seguridad Obligatorias en el Frontend
1.  **Auto-Lock por inactividad:** Si el usuario no interactúa durante $X$ minutos (configurable, ej. 15 min), el estado en Zustand se limpia por completo y se redirige a `/unlock`.
2.  **Limpieza de portapapeles:** Al pulsar cualquier botón de "Copiar secreto", se programa un temporizador (ej. 30 segundos) que sobrescribe el portapapeles con una cadena vacía.
3.  **Recarga de página:** Al recargar (`F5`), la sesión HTTP (`HttpOnly` cookie) sigue válida, pero las claves en RAM desaparecen; la app redirige automáticamente a `/unlock` para pedir la Contraseña Maestra o Passkey.
4.  **Cero dependencias externas en runtime:** Sin scripts de analítica, sin CDNs externos y con cabecera CSP estricta (`script-src 'self'`).

---

## 2. Estructura Global de Navegación (App Shell)

Presente en todas las rutas privadas una vez desbloqueada la bóveda.

### Barra Lateral (Sidebar)
*   **Selector de Organización / Proyecto (Dropdown):**
    *   Lista de proyectos a los que el usuario tiene acceso.
    *   Enlace rápido: `Ver todos los proyectos` (`/projects`).
    *   Botón: `+ Nuevo proyecto`.
*   **Enlaces de Navegación del Proyecto Activo:**
    *   `Secretos` (`/projects/:projectId/secrets`)
    *   `Entornos` (`/projects/:projectId/environments`)
    *   `Miembros y Accesos` (`/projects/:projectId/members`) — *Muestra contador numérico de miembros y aviso si hay claves pendientes de envolver.*
    *   `Service Tokens y CLI` (`/projects/:projectId/tokens`)
    *   `Audit Logs` (`/projects/:projectId/audit-logs`)
*   **Enlaces Globales / Seguridad:**
    *   `Claves y Recuperación` (`/security/keys`)
    *   `Configuración de Organización` (`/settings/organization`) — *Solo visible para Admins de Org.*
*   **Bloque Inferior (Estado y Usuario):**
    *   Indicador de estado criptográfico (ej. "Bóveda desbloqueada en RAM").
    *   Botón: `Bloquear bóveda ahora` (limpia RAM y lleva a `/unlock`).
    *   Enlace de perfil de usuario (`/settings/account`) + Botón `Cerrar sesión`.

### Barra Superior (Topbar)
*   **Breadcrumbs dinámicos:** Enlaces clicables (`Organización > Proyecto > Sección / Entorno`).
*   **Botón / Input de Búsqueda Global (`Ctrl+K` / `Cmd+K`):** Abre la paleta de comandos para saltar entre proyectos o buscar claves de secretos ya descifrados en memoria.
*   **Botón de Notificaciones / Alertas:** Despliega avisos críticos (ej. "Tienes 1 miembro esperando aprobación de clave", "Rotación recomendada tras revocar a un usuario").

---

## 3. Inventario Completo de Páginas, Rutas, Botones y Enlaces

### Módulo A: Autenticación, Desbloqueo y Recuperación (Rutas Públicas / Semi-públicas)

#### 1. Inicio de Sesión (`/login`)
*   **Campos:** Email, Contraseña Maestra (con botón `Ver/Ocultar`).
*   **Botones:**
    *   `Iniciar sesión` (deriva `AuthHash` y `MasterKey` en Web Worker, autentica y descifra `PrivateKey`).
    *   `Iniciar sesión con Passkey` (WebAuthn, si el usuario lo tiene configurado).
*   **Paso condicional (Modal o paso 2 si tiene MFA):** Input de código TOTP (6 dígitos) + Botón `Verificar`.
*   **Enlaces:**
    *   `¿No tienes cuenta? Regístrate` (`/register`)
    *   `¿Olvidaste tu contraseña? Usar Recovery Kit` (`/recover`)

#### 2. Registro y Generación de Bóveda (`/register`)
*   **Paso 1 — Datos de cuenta:**
    *   Campos: Nombre completo, Email, Contraseña Maestra (con medidor de entropía), Confirmar Contraseña Maestra.
    *   Botón: `Crear cuenta y generar claves` (genera par de claves asimétricas en cliente, cifra clave privada y sube clave pública).
    *   Enlace: `¿Ya tienes cuenta? Inicia sesión` (`/login`).
*   **Paso 2 — Kit de Recuperación (Obligatorio antes de entrar):**
    *   Muestra la clave de recuperación generada en cliente.
    *   Botones: `Descargar Recovery Kit (PDF/TXT)`, `Copiar clave de recuperación`.
    *   Checkbox obligatorio: *"Entiendo que Zek no puede recuperar mi contraseña si pierdo este kit"*.
    *   Botón: `Continuar al Dashboard` (habilitado solo tras marcar el checkbox).

#### 3. Desbloqueo de Bóveda (`/unlock`)
*   *Aparece cuando existe sesión HTTP activa pero las claves no están en RAM (tras recargar o tras Auto-Lock).*
*   **Elementos:** Muestra email del usuario actual.
*   **Campos:** Contraseña Maestra.
*   **Botones:**
    *   `Desbloquear bóveda`
    *   `Desbloquear con Passkey` (si aplica)
    *   `Cerrar sesión y cambiar de cuenta` (cierra sesión HTTP y lleva a `/login`).

#### 4. Recuperación de Cuenta (`/recover`)
*   **Campos:** Email, Input o subida de archivo para el *Recovery Kit*, Nueva Contraseña Maestra, Confirmar Nueva Contraseña Maestra.
*   **Botones:**
    *   `Descifrar y restablecer contraseña` (descifra la `PrivateKey` con la clave de recuperación y la vuelve a cifrar con la nueva `MasterKey`).
*   **Enlace:** `Volver a iniciar sesión` (`/login`).

#### 5. Aceptar Invitación (`/invite/:token`)
*   **Elementos:** Muestra nombre de la organización/proyecto que invita y quién envía la invitación.
*   **Botones:**
    *   Si ya tiene cuenta: `Iniciar sesión y aceptar invitación`.
    *   Si es usuario nuevo: `Crear cuenta para aceptar` (redirige a `/register` conservando el token).

---

### Módulo B: Proyectos, Secretos y Entornos (Núcleo)

#### 6. Lista de Proyectos (`/projects`)
*   **Barra de acciones:** Input de búsqueda de proyectos, Selector de orden (Recientes, Alfabético), Botón `+ Nuevo Proyecto`.
*   **Lista / Tarjetas de Proyectos:**
    *   Enlace principal al proyecto (`/projects/:projectId/secrets`).
    *   Metadatos visibles: Número de entornos, número de secretos, número de miembros, fecha de última actualización.
    *   Menú de acciones rápidas por proyecto (`...`): `Abrir secretos`, `Gestionar miembros`, `Configuración del proyecto`, `Eliminar proyecto` (solo Admin).
*   **Modal `Crear Proyecto`:**
    *   Campos: Nombre del proyecto, Descripción opcional, Entornos iniciales por defecto (checkboxes: `Development`, `Staging`, `Production`).
    *   Botón: `Crear proyecto` (genera `ProjectKey` aleatoria en cliente y la envuelve con la clave pública del creador).

#### 7. Gestor de Secretos (`/projects/:projectId/secrets`)
*   **Selector de Entorno (Pestañas / Segmented Control):**
    *   Pestaña por cada entorno existente (ej. `Development (14)`, `Staging (19)`, `Production (28)`).
    *   Botón: `+ Gestionar entornos` (lleva a `/projects/:projectId/environments`).
*   **Barra de Acciones Principales:**
    *   Botón primario: `+ Nuevo Secreto`.
    *   Botón: `Importar .env`.
    *   Botón: `Exportar .env` (con aviso de seguridad antes de descargar texto plano).
    *   Botón: `Conectar CLI` (abre modal con comandos listos para copiar).
*   **Barra de Filtrado y Acciones en Lote:**
    *   Input: `Filtrar por nombre o etiqueta...` (filtra en tiempo real en memoria RAM).
    *   Chips/Filtros de etiquetas: `Todos` + tags creados por el equipo (`Database`, `Payments`, `Auth`, etc.).
    *   Botón toggle: `Revelar todos` / `Ocultar todos`.
    *   Menú desplegable `Acciones en lote` (activo al seleccionar checkboxes): `Copiar a otro entorno`, `Añadir etiqueta`, `Eliminar seleccionados`.
*   **Tabla de Secretos (Filas):**
    *   Checkbox de selección múltiple (en cabecera y en cada fila).
    *   Nombre de la clave (`DATABASE_URL`), etiquetas y metadata (última modificación y autor).
    *   Valor enmascarado (`••••••••••••`).
    *   **Botones por fila:**
        *   `Ver / Ocultar valor` (icono ojo).
        *   `Copiar valor` (copia y activa temporizador de limpieza de 30s).
        *   `Ver detalles / Historial` (abre el Drawer lateral).
        *   `Editar` (abre modal de edición o edición inline).
        *   `Eliminar` (abre confirmación).
*   **Panel Lateral / Drawer de Detalle del Secreto (al seleccionar una fila):**
    *   Cabecera con nombre de la clave y botón `Cerrar`.
    *   Valor actual + Botones `Ver/Ocultar` y `Copiar`.
    *   Campo de comentarios/notas cifradas.
    *   **Historial de versiones:** Lista cronológica (`v3`, `v2`, `v1`) con autor y fecha.
        *   Botones por versión anterior: `Ver valor`, `Restaurar esta versión`.
    *   **Sección rápida de CLI:** Comando `zek run --env prod -- ...` con botón `Copiar comando`.
*   **Modal `Crear / Editar Secreto`:**
    *   Campos: Clave (validación formato `MAYUS_CON_GUIONES`), Valor (textarea multilínea para certificados/claves privadas), Entornos donde aplicarlo (checkboxes), Etiquetas, Comentario opcional.
    *   Botones: `Cancelar`, `Guardar y cifrar`.
*   **Modal `Importar .env`:**
    *   Área de arrastrar y soltar archivo `.env` o pegar texto directamente.
    *   Vista previa local de las claves detectadas (marcando conflictos si una clave ya existe).
    *   Selector de política de conflictos: `Sobrescribir existentes` / `Omitir existentes`.
    *   Botones: `Cancelar`, `Cifrar e importar X secretos`.

#### 8. Gestión de Entornos (`/projects/:projectId/environments`)
*   **Barra de acciones:** Botón `+ Nuevo Entorno`.
*   **Lista de Entornos:**
    *   Nombre, slug (usado por la CLI, ej. `prod`), cantidad de secretos.
    *   Toggle de protección: `Requerir confirmación extra para editar/borrar`.
    *   Botones por entorno: `Ir a secretos`, `Renombrar`, `Clonar secretos desde otro entorno`, `Eliminar entorno`.
*   **Modal `Crear / Editar Entorno`:** Campos Nombre y Slug + Botones `Cancelar`, `Guardar`.

---

### Módulo C: Equipo, Roles y Criptografía de Grupo

#### 9. Miembros y Control de Acceso (`/projects/:projectId/members`)
*   **Banner condicional de acción requerida:**
    *   Si hay usuarios que aceptaron invitación pero aún no tienen su copia de la `ProjectKey` envuelta: Botón `Aprobar y cifrar claves para X miembros pendientes` (el navegador del Admin descarga sus claves públicas, envuelve la `ProjectKey` y las sube).
*   **Barra de acciones:** Input de búsqueda de miembros, Botón `+ Invitar Miembro`.
*   **Tabla de Miembros:**
    *   Nombre, Email, Rol (`Admin`, `Developer`, `Viewer`), Estado de clave criptográfica (`Verificada E2EE` / `Pendiente de cifrado`), Entornos permitidos (ej. acceso solo a `dev` y `staging`, bloqueado en `prod`).
    *   **Botones/Controles por fila (solo Admin):**
        *   Selector de Rol (`Admin` / `Developer` / `Viewer`).
        *   Botón `Configurar permisos por entorno` (abre modal con checkboxes por entorno: Lectura / Escritura).
        *   Botón `Ver huella pública (Fingerprint)` (para verificación manual de identidad).
        *   Botón `Revocar acceso`.
*   **Modal `Invitar Miembro`:**
    *   Campos: Email del usuario, Rol inicial, Entornos permitidos.
    *   Botones: `Cancelar`, `Enviar invitación`.
*   **Modal `Revocar Acceso y Rotación de Clave` (Flujo crítico):**
    *   Explica que se generará una nueva `ProjectKey_v(n+1)` y se re-cifrarán todos los secretos en el navegador para el resto del equipo.
    *   Checkbox opcional: *"Generar lista de secretos expuestos que debo rotar en proveedores externos"*.
    *   Botones: `Cancelar`, `Revocar y rotar clave del proyecto`.

---

### Módulo D: Automatización, CLI y CI/CD

#### 10. Service Tokens y CLI (`/projects/:projectId/tokens`)
*   **Pestaña 1: Service Tokens (para CI/CD y servidores)**
    *   Botón: `+ Generar Service Token`.
    *   Tabla de tokens activos: Nombre, Entorno asignado, Permisos (`Solo lectura` / `Lectura y escritura`), Fecha de creación, Fecha de expiración, Último uso.
    *   Botón por fila: `Revocar token`.
    *   **Modal `Crear Service Token`:**
        *   Campos: Nombre descriptivo (ej. `GitHub Actions Prod`), Entorno, Permisos, Expiración (`7 días`, `30 días`, `90 días`, `Sin expiración`).
        *   Botón: `Generar token`.
        *   **Paso 2 del Modal (Visualización única):** Muestra el token completo (`st.<id_publico>.<clave_simetrica>`) con aviso de que nunca volverá a mostrarse + Botón `Copiar token` + Botón `Entendido, cerrar`.
*   **Pestaña 2: Guía Rápida CLI e Integraciones**
    *   Snippets copiables (cada uno con botón `Copiar`):
        *   Instalación de CLI (`brew` / `curl` / `go install`).
        *   Login (`zek login`) e inicialización (`zek init`).
        *   Ejecución en RAM (`zek run --env dev -- npm run dev`).
        *   Plantillas YAML listas para **GitHub Actions**, **GitLab CI** y **Docker**.

---

### Módulo E: Auditoría y Cumplimiento

#### 11. Registro de Auditoría (`/projects/:projectId/audit-logs` y `/org/audit-logs`)
*   **Barra de Filtros:**
    *   Selector de Actor (Usuario o Service Token).
    *   Selector de Acción (`SECRET_READ`, `SECRET_CREATED`, `SECRET_UPDATED`, `SECRET_DELETED`, `MEMBER_REVOKED`, `KEY_ROTATED`, `TOKEN_CREATED`, `LOGIN_FAILED`).
    *   Selector de Entorno.
    *   Selector de Rango de Fechas.
    *   Botones: `Aplicar filtros`, `Limpiar filtros`, `Exportar CSV`, `Exportar JSON`.
*   **Tabla de Eventos (Solo lectura / Inmutable):**
    *   Timestamp exacto, Actor, Acción, Recurso afectado (ej. `Production / STRIPE_SECRET_KEY`), Dirección IP, Origen (`Web`, `CLI`, `Service Token`).
    *   Botón por fila: `Ver detalle` (abre modal con el JSON completo del evento, User-Agent y metadatos).
*   **Paginación:** Controles `Anterior`, `Siguiente`, selector de filas por página.

---

### Módulo F: Seguridad, Claves y Configuración

#### 12. Claves Criptográficas y Recuperación (`/security/keys`)
*   **Sección 1 — Tu Identidad Criptográfica:**
    *   Muestra tu Clave Pública y su huella digital (SHA-256 Fingerprint).
    *   Botón: `Copiar clave pública`, Botón: `Copiar fingerprint`.
*   **Sección 2 — Kit de Recuperación:**
    *   Estado del kit y fecha de creación.
    *   Botón: `Regenerar y descargar nuevo Recovery Kit` (requiere reintroducir Contraseña Maestra).
*   **Sección 3 — Cambiar Contraseña Maestra:**
    *   Campos: Contraseña Maestra actual, Nueva Contraseña Maestra, Confirmar nueva contraseña.
    *   Botón: `Actualizar contraseña y re-cifrar clave privada` (re-cifra la `PrivateKey` localmente sin necesidad de re-cifrar los proyectos).

#### 13. Configuración de Cuenta (`/settings/account`)
*   **Sección Perfil:** Campos Nombre, Email + Botón `Guardar cambios`.
*   **Sección MFA (Autenticación en dos pasos):**
    *   Bloque TOTP (App autenticadora): Botón `Activar 2FA` (abre modal con QR y códigos de respaldo) o `Desactivar 2FA`.
    *   Bloque Passkeys (WebAuthn): Lista de llaves registradas + Botón `+ Registrar nueva Passkey` + Botón `Eliminar` por llave.
*   **Sección Preferencias de Seguridad Local:**
    *   Selector de tiempo de Auto-Lock (`5 min`, `15 min`, `30 min`, `1 hora`).
    *   Selector de tiempo de limpieza de portapapeles (`15 s`, `30 s`, `60 s`).
    *   Botón: `Guardar preferencias`.
*   **Sección Sesiones Activas:**
    *   Lista de dispositivos/navegadores y sesiones CLI activas (IP, SO, última actividad).
    *   Botón por fila: `Revocar sesión`.
    *   Botón global: `Cerrar sesión en todos los demás dispositivos`.

#### 14. Configuración de Organización (`/settings/organization`) — *Solo Admins*
*   **Datos generales:** Nombre de la organización + Botón `Guardar`.
*   **Políticas de Seguridad Corporativa:**
    *   Toggle: `Exigir MFA obligatorio a todos los miembros`.
    *   Selector: `Tiempo máximo de sesión permitida`.
    *   Lista blanca de IPs opcional (CIDR) + Botones `Añadir IP` / `Eliminar`.
    *   Botón: `Guardar políticas`.
*   **Zona de Peligro:** Botón `Eliminar organización` (requiere escribir el nombre exacto de la organización para confirmar).

---

### Módulo G: Vistas de Estado y Error

*   **`404` Página no encontrada:** Mensaje claro + Botón `Volver a Proyectos`.
*   **`403` Acceso denegado / Clave pendiente:** Si un usuario fue invitado pero ningún administrador ha envuelto su `ProjectKey` todavía, muestra un estado específico explicando que está esperando aprobación criptográfica + Botón `Comprobar estado de nuevo`.
*   **Banner de Conexión Perdida:** Aviso superior con botón `Reintentar conexión`.

---

## 4. Estructura de Carpetas Recomendada (Frontend)

Organización modular orientada a *features* con aislamiento estricto de la capa criptográfica:

```text
frontend/
├── public/
├── src/
│   ├── app/                  # Configuración de Router, Providers (MUI, Query) y AppShell
│   ├── crypto/               # Motor Zero-Knowledge aislado (100% testeado)
│   │   ├── argon2.worker.ts  # Web Worker para derivación de claves sin congelar la UI
│   │   ├── aes.ts            # Cifrado/descifrado AES-256-GCM
│   │   ├── asymmetric.ts     # Generación de pares y Key Wrapping (X25519 / RSA-OAEP)
│   │   └── recovery.ts       # Lógica del Recovery Kit
│   ├── stores/               # Estado en memoria RAM (Zustand: vaultStore, uiStore)
│   ├── api/                  # Cliente HTTP (fetch/axios) y hooks de TanStack Query
│   ├── features/
│   │   ├── auth/             # Login, Register, Unlock, Recover, Invite
│   │   ├── projects/         # Lista y creación de proyectos
│   │   ├── secrets/          # Tabla de secretos, drawer, import/export .env, historial
│   │   ├── environments/     # Gestión de entornos
│   │   ├── members/          # RBAC, aprobación de claves y flujo de revocación/rotación
│   │   ├── tokens/           # Service Tokens y guía CLI
│   │   ├── audit/            # Audit Logs y exportación
│   │   └── settings/         # Claves, cuenta, MFA, sesiones y organización
│   └── shared/               # Componentes reutilizables, hooks (useAutoLock, useClipboard)
└── tests/                    # Tests E2E con Playwright
```