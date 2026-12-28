---
title: App de escritorio
description: La misma web, con el código en tu equipo. Instalarla en macOS y Linux, y qué no hace todavía.
---
La web de Zek la sirve tu propio servidor. Si alguien lo controla, puede cambiar la página para robarte la contraseña al escribirla. La app evita ese ataque: lleva la interfaz y el cifrado dentro, y al servidor solo le pide datos.

Por lo demás es igual que la web. Úsala si guardas secretos delicados o si no administras tú el servidor. Necesita un servidor 1.1 o posterior.

## Instalar

Descarga el paquete de la [última versión](https://github.com/dgtovar24/zek/releases/latest) y [comprueba su firma](/docs/verificar/#cli).

| Sistema | Archivo |
| --- | --- |
| macOS con chip de Apple | `zek_desktop_darwin_arm64.zip` |
| macOS con Intel | `zek_desktop_darwin_amd64.zip` |
| Linux | `zek_desktop_linux_amd64.tar.gz` |

No hay paquete para Windows.

### macOS

Descomprime el archivo y mueve `Zek` a Aplicaciones. Todavía no está certificada por Apple, así que la primera vez macOS se niega a abrirla:

1. Intenta abrirla una vez.
2. Ve a **Ajustes del Sistema > Privacidad y seguridad** y baja hasta el aviso sobre Zek.
3. Pulsa **Abrir igualmente**. Hazlo solo si has comprobado la firma.

### Linux

Descomprime el archivo y ejecuta `zek-desktop`. En Ubuntu 23.10 o posterior, el sistema bloquea el aislamiento que usa la app. Se arregla una vez, desde su carpeta:

```sh
sudo chown root chrome-sandbox && sudo chmod 4755 chrome-sandbox
```

No la ejecutes con `--no-sandbox`: le quitarías esa protección.

## Usarla

Escribe la dirección de tu servidor o pega un enlace de invitación, y pulsa **Conectar**. La lista de servidores es lo único que guarda en disco.

- Al cerrar la app se cierra también la sesión.
- La bóveda se bloquea al bloquear la pantalla o suspender el equipo. También con `⌘ L` en Mac o `Ctrl L` en Linux.
- Para cambiar de servidor, `⇧ ⌘ O` en Mac o `Ctrl Mayús O` en Linux.

### Con un certificado propio

Si tu servidor usa la autoridad de Caddy, como en `localhost` o en una red interna, el sistema tiene que confiar en ella. Consigue `zek-ca.crt` como explica [certificados](/docs/operacion/#certificados) y añádelo:

- **macOS:** ábrelo con Acceso a Llaveros y marca **Confiar siempre**.
- **Linux:** `certutil -d sql:$HOME/.pki/nssdb -A -t C,, -n zek -i zek-ca.crt`.

## Límites

- **Sin passkeys.** Si tu cuenta solo tiene una passkey como segundo factor, activa antes una [app autenticadora](/docs/cuenta/#segundo-factor) desde el navegador.
- **No se actualiza sola.** Instala las versiones nuevas cuando salgan: corrigen también fallos de seguridad del motor que usa. Si no es compatible con tu servidor, lo dice y no se conecta.
- **Un enlace de invitación abierto en el navegador carga la web del servidor.** Pégalo en la app.
- **No te protege de tu propio equipo.** Un programa malicioso con tu usuario puede leer la pantalla o el teclado.
- **Cada persona elige.** El servidor no puede obligar al equipo a usar la app.
