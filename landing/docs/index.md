---
title: Qué es Zek
description: Zek guarda los secretos y variables de entorno de tu equipo cifrados, en tu propio servidor, y se los pasa a tus programas en memoria.
---
Zek es un gestor de secretos y variables de entorno para equipos de desarrollo. Sustituye a los archivos `.env` que se pasan por el chat o por correo.

Todo se cifra en tu navegador o en tu terminal **antes** de salir de tu equipo. El servidor, que alojas tú, guarda bloques que no puede abrir. Ni quien lo administra ni quien robe una copia de la base de datos puede leer tus secretos.

## Las piezas

| Pieza | Para qué sirve |
| --- | --- |
| **Servidor** | Guarda los datos cifrados, decide quién puede pedirlos y anota lo que pasa. Se instala con Docker |
| **Web** | Gestionar proyectos, secretos, personas, permisos y auditoría. La sirve tu propio servidor |
| **CLI** (`zek`) | Usar los secretos desde la terminal y desde CI/CD |
| **[App de escritorio](/docs/escritorio/)** | Opcional. La misma web, pero con el código en tu equipo y no en el servidor |
| **[Operador de Kubernetes](/docs/kubernetes/)** | Opcional. Mantiene al día los secretos de un clúster |

## Cómo se usa, en corto

```sh
zek login https://zek.tuempresa.com
zek init                    # vincula la carpeta a un proyecto
zek push .env               # sube lo que ya tienes, cifrado
zek run -- npm run dev      # arranca tu programa con los secretos en memoria
```

A partir de ahí puedes borrar el `.env`. Quien se una al equipo solo necesita `zek login` y `zek run`.

## Por dónde seguir

- **Quieres probarlo:** [inicio rápido](/docs/inicio-rapido/), de cero a tu primer `zek run`.
- **Te han invitado a un equipo:** [aceptar una invitación](/docs/equipo/#aceptar-una-invitación) e [instalar la CLI](/docs/cli/#instalar).
- **Vas a instalarlo en tu empresa:** [instalar el servidor](/docs/servidor/) y [operarlo](/docs/operacion/).
- **Quieres usarlo en CI/CD:** [Service Tokens](/docs/ci-cd/), o el [operador](/docs/kubernetes/) si usas Kubernetes.
- **Trabajas con un agente de IA:** [enséñale los nombres, no los valores](/docs/mcp/).
- **Ya usas la 1.0:** [qué cambia en la 1.1](/docs/operacion/#pasar-de-la-10-a-la-11).
- **Tienes que decidir si es seguro:** [qué protege y qué no](/docs/seguridad/).

> [!WARNING]
> Ninguna auditoría externa ha revisado Zek todavía. Lee [qué protege y qué no](/docs/seguridad/) antes de guardar secretos importantes.

Zek es de código abierto, con licencia MIT: puedes usarlo, modificarlo y distribuirlo, también en productos comerciales.
