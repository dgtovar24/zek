---
title: Equipo y permisos
description: Invitar a personas, aprobar su acceso, elegir su rol y revocarlo.
---
Dar acceso tiene tres pasos: invitas, la persona crea su cuenta y alguien con la clave la aprueba.

## Roles en un proyecto

| | Admin | Developer | Viewer |
| --- | --- | --- | --- |
| Leer secretos | Todos los entornos | Los que elijas | Los que elijas |
| Cambiar secretos y aprobar [propuestas](/docs/proyectos/#exigir-que-otra-persona-apruebe) | Todos los entornos | Los que elijas con escritura | No |
| Gestionar entornos, miembros y Service Tokens | Sí | No | No |
| Borrar para siempre lo que está en la papelera | Sí | No | No |
| Ver la auditoría del proyecto | Sí | No | No |

Además hay dos roles en la organización. Un **Miembro** solo ve los proyectos en los que participa. Un **Admin de la organización** gestiona la organización y todos sus proyectos, pero tampoco puede leer un entorno hasta que alguien le aprueba la clave.

## Invitar

1. En **Miembros y accesos**, pulsa **Invitar miembro**.
2. Escribe el nombre de usuario que tendrá, su rol, los entornos y cuándo caduca la invitación: 24 horas, 3 días o 7 días.
3. Entrega el enlace, o el código QR, por un canal cifrado como Signal. Zek no envía correos.

El enlace sirve una vez, solo para ese usuario, y se muestra solo en ese momento. Incluye tu huella, para que quien lo reciba compruebe que la invitación es tuya.

Si la persona ya está en la organización, usa **Añadir del equipo** y no hará falta enlace.

## Aceptar una invitación

1. Abre el enlace y pulsa **Crear cuenta para aceptar**. Si ya tienes cuenta en ese servidor, inicia sesión.
2. Elige una contraseña maestra larga. Zek no acepta contraseñas de menos de 12 caracteres ni fáciles de adivinar.
3. Guarda tu [Recovery Kit](/docs/conceptos/#recovery-kit).
4. Avisa a quien te invitó: falta que apruebe tu clave.

Hasta entonces verás «Falta aprobar tu clave». No es un error: ni siquiera el servidor puede dártela.

## Aprobar a alguien

Cuando la persona haya creado su cuenta, sale un aviso en **Miembros y accesos**. Pulsa **Aprobar y cifrar claves**.

![Aprobar a una persona comprobando su huella](/img/docs/aprobar.webp)

Llama a esa persona y pídele que te lea su huella. La tiene en **Claves y recuperación**. Si coincide cifra a cifra, marca la casilla y aprueba.

Puedes aprobar sin comprobarla, pero entonces te fías de que el servidor te haya dado la clave correcta. Solo puedes aprobar los entornos cuya clave tienes; los demás los aprobará otra persona.

> [!WARNING]
> Si Zek dice que **la clave de alguien ha cambiado**, no le des acceso. Habla antes con esa persona y con quien administra el servidor: puede ser un ataque.

## Cambiar permisos

En el menú de cada persona, **Configurar permisos por entorno**. Dar acceso a un entorno nuevo requiere aprobar su clave. Quitarlo rota la del entorno que pierde.

## Revocar el acceso

En el menú de la persona, **Revocar acceso**. En una sola operación, Zek:

1. le quita el acceso;
2. genera claves nuevas para los entornos que podía leer y vuelve a cifrar sus secretos para el resto;
3. te da la **lista de secretos que conviene cambiar** en su origen.

![Revocar a una persona y rotar las claves](/img/docs/revocar.webp)

El tercer paso importa: lo que esa persona ya leyó, lo sabe. Rotar la clave impide que lea lo nuevo, pero solo cambiar la contraseña de la base de datos o la clave del proveedor invalida lo que vio.

Los Service Tokens que creó esa persona dejan de funcionar. Los demás siguen valiendo: si pudo copiar alguno, marca **Revocar también los demás Service Tokens, por si los copió**.

### Expulsar de la organización

En **Organización > Personas**. Pierde al instante el acceso a todos los proyectos y se anulan los Service Tokens que creó y las invitaciones que envió. Los entornos afectados quedan marcados con **Rotación recomendada** para que alguien con la clave los rote.
