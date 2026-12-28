# 0011. La app de escritorio lleva la web dentro

**Contexto.** La página la sirve el mismo servidor en el que no se confía. Quien lo controle puede cambiarla y robar la contraseña al escribirla. Ninguna cabecera lo evita, porque las cabeceras también las pone él.

**Decisión.**

- La app contiene la misma web compilada, sin una segunda interfaz que mantener. Intercepta todas las peticiones de la página: el código sale siempre de la app y solo `/api/` llega al servidor.
- De esas respuestas solo pasan JSON y CSV, y se descartan sus cabeceras. No se siguen redirecciones.
- La página conserva el origen del servidor (`https://zek.tuempresa.com`). Así valen la cookie `__Host-`, la comprobación de origen y los enlaces de invitación sin rebajar nada en el servidor.
- La página no tiene ningún acceso a la app: sin `preload`, con sandbox y en una sesión que solo existe en memoria.
- Electron, y no Tauri. Tauri pesa mucho menos, pero usa el motor de cada sistema: WebKit en macOS y Linux no permite interceptar `https`, así que habría que cambiar el origen y abrir la API a él. Electron lleva el mismo Chromium con el que se prueba la web.

**Consecuencias.**

- Unos 120 MB de descarga, y hay que publicar una versión cuando Electron corrige un fallo grave.
- La app y el servidor pueden ser de versiones distintas. `GET /status` incluye `api`, un número que **hay que subir en `backend/internal/http/version.go` con cada cambio incompatible**. La app avisa si no coincide.
- Sin passkeys: el sistema solo las permite a apps firmadas para un dominio concreto, y aquí cada empresa tiene el suyo. En la app se entra con contraseña y, si la cuenta lo tiene, código TOTP.
- La confianza pasa del servidor a quien publica la app. Por eso va con las mismas [firmas](0009-publicacion-firmada.md) que la CLI.
