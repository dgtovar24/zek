# App de escritorio

La misma interfaz que la web, con una diferencia: el código está en tu equipo. El servidor solo recibe y entrega datos, así que aunque alguien lo controle no puede cambiarte la página para robarte la contraseña. El resto de lo que podría hacer sigue en el [modelo de amenazas](../THREAT_MODEL.md).

## Instalar

Descarga el paquete de la página de la versión y [comprueba su firma](verificar.md).

**macOS.** Descomprime el `.zip` y mueve `Zek` a Aplicaciones. Todavía no está certificada por Apple (hace falta una cuenta de desarrollador de pago), así que la primera vez macOS se niega a abrirla. Ve a **Ajustes del Sistema > Privacidad y seguridad**, baja hasta el aviso sobre Zek y pulsa **Abrir igualmente**. Hazlo solo si has comprobado la firma.

**Linux.** Descomprime el `.tar.gz` y ejecuta `zek-desktop`. En Ubuntu 23.10 o posterior, AppArmor bloquea el sandbox de Chromium en programas descargados. Desde la carpeta de la app: `sudo chown root chrome-sandbox && sudo chmod 4755 chrome-sandbox`. No la ejecutes con `--no-sandbox`.

No hay paquete para Windows: nadie lo ha probado.

## Usarla

Escribe la dirección de tu servidor o pega un enlace de invitación. La app recuerda los servidores, y es lo único que guarda en disco. Al cerrarla se cierra también la sesión.

- **Bloquear bóveda:** ⌘L. También se bloquea al bloquear la pantalla o suspender el equipo.
- **Cambiar de servidor:** ⇧⌘O.

Si el servidor usa la autoridad propia de Caddy (`localhost`, IP o dominios internos), el sistema tiene que confiar en ella. Extrae `zek-ca.crt` como explica [operación](operacion.md#certificados). En macOS, ábrelo con Acceso a Llaveros y marca **Confiar siempre**. En Linux: `certutil -d sql:$HOME/.pki/nssdb -A -t C,, -n zek -i zek-ca.crt`. No hay forma de saltarse la comprobación.

## Límites

- **Sin passkeys.** Si tu cuenta solo tiene una passkey como segundo factor, activa también una app autenticadora desde el navegador.
- **No se actualiza sola.** Si el servidor es más nuevo, la app lo dice y no se conecta hasta que instales la versión que corresponde. Aunque no lo diga, instala las versiones nuevas: corrigen también fallos de Chromium.
- **Un enlace de invitación abierto en el navegador carga la web del servidor.** Pégalo en la app.
- **La app no te protege de tu propio equipo.** Un programa malicioso con tu usuario puede leer la pantalla o el teclado.

## Cómo está hecha

`desktop/src/responses.js` decide qué recibe la página y es lo que conviene revisar primero. El porqué está en la [decisión 0011](adr/0011-app-de-escritorio.md).

```sh
make desktop              # prepara desktop/build/app
cd desktop && npm start   # la abre
make release-desktop      # paquetes en release/ (en Linux x64)
```

Las pruebas (`frontend/tests/escritorio.spec.ts`) abren la app contra la imagen de producción y contra un servidor que sirve una web modificada: comprueban que un navegador la ejecuta y que la app ni siquiera la pide.
