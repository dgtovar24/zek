---
title: Tu cuenta
description: Contraseña maestra, segundo factor, passkeys, Recovery Kit y sesiones.
---
## Contraseña maestra

Cámbiala en **Claves y recuperación**. Se cierran tus demás sesiones, y tu Recovery Kit sigue sirviendo.

Tiene que tener 12 caracteres o más y no ser fácil de adivinar. Una frase de cuatro o cinco palabras al azar es larga y se recuerda bien.

## Si la olvidas

1. Abre **¿Olvidaste la contraseña?** en la pantalla de entrada.
2. Escribe tu usuario y la clave del Recovery Kit, o sube el archivo TXT.
3. Elige una contraseña nueva.

Se cierran todas tus sesiones y recibes un kit nuevo. El anterior deja de valer. Si tampoco tienes el kit, mira [qué hacer](/docs/problemas/#alguien-olvidó-la-contraseña).

Si crees que otra persona ha visto tu kit, genera otro en **Claves y recuperación**.

## Segundo factor

Hay dos formas, y puedes usar las dos. Están en **Tu cuenta**, que se abre pulsando tu nombre.

**App autenticadora.** Escanea el código QR con Aegis, 1Password, Google Authenticator u otra. Al activarla recibes códigos de respaldo de un solo uso: guárdalos por si pierdes el teléfono.

**Passkey.** Tu huella, tu cara o una llave de seguridad. Las compatibles abren también la bóveda, sin escribir la contraseña. Zek te dice al registrarla si la tuya lo es.

> [!NOTE]
> La terminal no puede usar passkeys. Si vas a usar la CLI, activa también una app autenticadora.

## Preferencias de seguridad

| Ajuste | Opciones | De serie |
| --- | --- | --- |
| Bloquear la bóveda sin actividad | 5, 15, 30 o 60 minutos | 15 minutos |
| Vaciar el portapapeles | 15, 30 o 60 segundos | 30 segundos |

**Bloquear bóveda ahora**, en el menú lateral, borra las claves de la memoria sin cerrar la sesión.

## Sesiones activas

La lista muestra los navegadores y terminales con tu sesión abierta, con su IP. Si no reconoces una, revócala y cambia la contraseña maestra.
