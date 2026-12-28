# Zek

Gestor de secretos y variables de entorno para equipos: autoalojable, de código abierto y con cifrado de extremo a extremo.

Los secretos se cifran en el navegador o en la terminal antes de salir de tu equipo. El servidor guarda bloques que no puede abrir: ni quien lo administra, ni quien robe una copia de la base de datos, puede leerlos.

- **Sin archivos `.env`.** `zek run -- npm run dev` pasa los secretos al programa en memoria.
- **Una clave por entorno.** Quien tiene acceso a `dev` no puede descifrar `prod`, aunque tenga la base de datos delante.
- **Sin terceros.** Ni correo, ni SMS, ni cuentas de Google. Funciona en una red sin Internet.
- **Revocar es rotar.** Al sacar a alguien se cambia la clave, se vuelve a cifrar el entorno y se avisa de lo que pudo ver.
- **Cada persona, sus valores.** Cambia un secreto solo para ti, sin tocar el del equipo ni enseñárselo a nadie.
- **Cambios con dos personas.** Un entorno puede exigir que otra persona apruebe lo que se modifica.
- **Red de seguridad.** `zek scan` avisa si vas a subir un secreto a git, y lo borrado espera 30 días en la papelera.
- **Auditoría encadenada.** Si alguien altera el registro desde la base de datos, se nota.

> [!WARNING]
> Ninguna auditoría externa ha revisado Zek todavía. Lee el [modelo de amenazas](THREAT_MODEL.md) antes de guardar secretos importantes.

## Instalar el servidor

Necesitas un equipo con Docker (Compose 2.24 o posterior), los puertos 80 y 443 libres y un dominio que apunte a él.

```sh
git clone https://github.com/dgtovar24/zek.git
cd zek/deploy
./setup.sh zek.tuempresa.com
docker compose up -d --build
docker compose logs zek
```

El último comando muestra un token que vale 15 minutos y un solo uso. Abre `https://zek.tuempresa.com/setup`, pégalo y crea el primer administrador. Si caduca, pide otro con `docker compose exec zek /zek-server bootstrap`.

Después, dos cosas que no conviene dejar para luego:

1. Guarda tu **Recovery Kit** en papel. Nadie puede restablecer tu contraseña, tampoco quien administra el servidor.
2. Guarda una copia de `deploy/secrets` y programa la de la base de datos: [copias de seguridad](docs/operacion.md#copias-de-seguridad).

Para probarlo en tu equipo usa `./setup.sh localhost`: Caddy crea su propio certificado y el navegador avisará de que no lo conoce. Para una red interna o un certificado propio, mira [operación](docs/operacion.md#certificados).

## Instalar la CLI

En macOS y Linux:

```sh
curl -fsSL https://getzek.vercel.app/install.sh | sh
```

[El instalador](landing/public/install.sh) descarga la última versión, comprueba su SHA-256 y la copia en `/usr/local/bin` o en `~/.local/bin`, sin `sudo`.

En Windows:

```sh
curl.exe -fLO https://github.com/dgtovar24/zek/releases/latest/download/zek_windows_amd64.tar.gz
tar -xf zek_windows_amd64.tar.gz zek.exe
```

También puedes bajar el paquete a mano desde [las versiones publicadas](https://github.com/dgtovar24/zek/releases) y [comprobar su firma](docs/verificar.md), usar `go install github.com/dgtovar24/zek/cli/cmd/zek@latest` o compilarla con `make cli`.

```sh
zek login https://zek.tuempresa.com
cd mi-proyecto
zek init                    # vincula la carpeta a un proyecto
zek push .env               # sube lo que ya tienes, cifrado
zek run -- npm run dev      # y borra el .env
```

En CI/CD se usa un Service Token en lugar de tu cuenta: [plantillas para GitHub Actions, GitLab y Docker](docs/ci.md). En Kubernetes, el [operador](docs/kubernetes.md) mantiene los `Secret` al día y los descifra dentro del clúster.

## Instalar la app de escritorio

La web la sirve tu propio servidor: si alguien lo controla, puede servir una página modificada que robe la contraseña al escribirla. La app lleva la interfaz y el cifrado dentro y al servidor solo le pide datos, así que ese ataque no le afecta.

Hay paquetes para macOS (`zek_desktop_darwin_arm64.zip` con chip de Apple, `…_amd64.zip` con Intel) y Linux. Cómo abrirla la primera vez y qué no hace todavía: [app de escritorio](docs/escritorio.md).

## Documentación

La guía de uso está en [getzek.vercel.app/docs](https://getzek.vercel.app/docs/) y se escribe en [`landing/docs`](landing/docs). Estos documentos son los técnicos:

| Documento | Para qué |
| --- | --- |
| [Operación](docs/operacion.md) | Certificados, copias, actualizaciones, auditoría y problemas habituales |
| [CI/CD](docs/ci.md) | Usar Zek en GitHub Actions, GitLab CI y Docker |
| [App de escritorio](docs/escritorio.md) | Instalarla, cómo se aísla del servidor y sus límites |
| [Kubernetes](docs/kubernetes.md) | Instalar y usar el operador |
| [Agentes de IA](docs/mcp.md) | Servidor MCP que enseña los nombres de los secretos, sin sus valores |
| [CLI](docs/zek_cli_spec.md) | Todos los comandos, variables y decisiones de seguridad |
| [Modelo de amenazas](THREAT_MODEL.md) | De qué protege Zek y de qué no |
| [Protocolo criptográfico](docs/zek_crypto_protocol.md) | Claves, formatos y qué se firma |
| [API y base de datos](docs/zek_backend_db_spec.md) | Endpoints, permisos y esquema |
| [Tecnologías](docs/zek_tech_stack.md) y [decisiones](docs/adr/) | Con qué está hecho y por qué |
| [Verificar una versión](docs/verificar.md) | Comprobar firmas y componentes |

Los documentos de partida son el [maestro](docs/zek_project_master_brief.md), el de [seguridad](docs/zek_security_spec.md) y el del [frontend](docs/zek_frontend_spec.md).

## Desarrollo

Necesitas Go 1.27.5, Node 24 y Docker.

```sh
(cd frontend && npm ci --ignore-scripts)
make dev      # http://localhost:5173, con recarga
make test     # pruebas de servidor, CLI y web
make e2e      # navegador y CLI reales contra la imagen de producción
make lint
make help     # el resto
```

```text
backend/    API en Go, migraciones y consultas SQL
cli/        zek, la herramienta de terminal, y el operador de Kubernetes
desktop/    app de escritorio: la misma web, dentro de Electron
frontend/   aplicación web en React
deploy/     Dockerfile, Compose, Caddy, Kubernetes y pruebas del despliegue
docs/       especificaciones, decisiones y vectores criptográficos
landing/    página de presentación, guía de uso e instalador de la CLI
```

Si encuentras un fallo de seguridad, no abras una incidencia pública: sigue [SECURITY.md](SECURITY.md).

## Licencia

[MIT](LICENSE). Puedes usar, modificar y distribuir Zek, también en productos comerciales, si conservas el aviso de la licencia.
