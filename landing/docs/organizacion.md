---
title: Organización y auditoría
description: Políticas de seguridad, recuperación por quórum y registro de actividad.
---
Los ajustes de **Organización** solo los ve quien la administra.

## Políticas de seguridad

Se aplican a todas las personas y también a las sesiones ya abiertas.

| Política | Qué hace |
| --- | --- |
| Exigir segundo factor | Quien no lo tenga solo podrá entrar en su cuenta para activarlo |
| Duración máxima de la sesión | De 1 hora a 30 días. El servidor aplica además su propio [máximo](/docs/operacion/#configuración-del-servidor), 24 horas de serie |
| Permitir solo estas IP | Direcciones o rangos, como `203.0.113.0/24`. Vacío admite cualquiera |

Antes de limitar las IP, comprueba que la tuya está en la lista. La página te la enseña.

## Recuperación por quórum

Resuelve un problema concreto: si se marchan todas las personas que tenían la clave de un entorno, sus secretos se pierden. Con el quórum, varios **custodios** juntos pueden recuperarla. Ninguno puede a solas, y el servidor tampoco.

### Activarla

1. En **Organización**, pulsa **Activar recuperación**.
2. Elige de 2 a 10 custodios que no dependan unos de otros.
3. Decide cuántos hacen falta. Con 2 de 3 puedes perder a uno.

Hazlo en cuanto seáis tres. Los entornos que cree después otra persona pueden quedar sin cubrir: Zek avisa a quien tiene su clave para que pulse **Proteger ahora**.

### Usarla

1. Alguien que administre la organización pulsa **Solicitar recuperación** y escribe el motivo.
2. Los custodios lo ven en sus avisos. Después de hablar con esa persona, cada uno pulsa **Entregar mi fragmento**.
3. Al reunir los necesarios, quien lo pidió pulsa **Recuperar claves**.

Si un custodio deja la empresa, desactívala y vuelve a crearla. La recuperación por quórum cubre los entornos, no las cuentas: para una persona sigue haciendo falta su Recovery Kit.

## Auditoría

Cada acción queda registrada con quién la hizo, cuándo, desde qué IP y si fue desde la web, la app, la CLI o un Service Token.

![Registro de auditoría con filtros](/img/docs/auditoria.webp)

- Quien administra un proyecto ve la suya. Quien administra la organización, todas.
- Puedes filtrar por persona, acción, proyecto, entorno y fechas, y exportar el resultado en CSV o JSON. Exportar también queda registrado.
- El servidor no sabe cómo se llaman los secretos: anota su identificador. La web les pone nombre si ya has abierto ese entorno.
- Leer un entorno, en la web o con `zek run`, cuenta como **Secretos leídos**.

Las entradas están encadenadas: cambiar o borrar una desde la base de datos se nota. Cómo comprobarlo está en [operar el servidor](/docs/operacion/#comprobar-la-auditoría).

## Varias organizaciones

Un mismo servidor admite varias, separadas entre sí. Solo puede crearlas la primera cuenta, la que se hizo con el token de arranque. Una persona puede pertenecer a más de una y cambiar desde el menú lateral.
