---
title: Proyectos y entornos
description: Crear proyectos, proteger y clonar entornos y rotar sus claves.
---
## Crear un proyecto

Cualquier miembro de la organización puede crear uno, y queda como su Admin. Elige con qué entornos empieza:

| Entorno | En la CLI | Protegido |
| --- | --- | --- |
| Development | `dev` | No |
| Staging | `staging` | No |
| Production | `prod` | Sí |

Las claves se generan en tu navegador en ese momento.

> [!NOTE]
> El nombre y la descripción del proyecto no se cifran, ni tampoco los nombres de los entornos. No escribas secretos ahí.

## Gestionar entornos

En **Entornos**, quien tenga el rol Admin puede:

- **Crear** otros, como `qa` o `demo`. El identificador es lo que se escribe tras `--env`: minúsculas, números y guiones, hasta 32 caracteres.
- **Renombrar.** Si cambias el identificador, avisa al equipo: los comandos con el antiguo dejarán de funcionar.
- **Proteger.** Con **Requerir confirmación extra**, cada cambio pide escribir el identificador, en la web y en la CLI.
- **Eliminar.** Borra sus secretos, su papelera, su historial y sus Service Tokens. No se puede deshacer.

## Exigir que otra persona apruebe

En los entornos delicados puedes hacer que nadie cambie un secreto a solas. Activa **Otra persona debe aprobar los cambios** en **Entornos**. Hacen falta al menos dos personas que puedan escribir en él y tengan su clave.

Desde entonces, crear, cambiar, eliminar o restaurar un secreto envía una **propuesta**, con un motivo opcional:

1. Quien la envía guarda como siempre, en la web o con la CLI.
2. Otra persona con permiso de escritura abre **Propuestas**, ve cómo estaba y cómo quedaría cada secreto, y pulsa **Aprobar y aplicar** o **Rechazar**.
3. Al aprobarla se aplica entera. Quien la envió puede **retirarla** antes.

![Una propuesta con siete cambios, lista para aprobar](/img/docs/propuesta.webp)

No hay excepciones: tampoco para quien administra. Los Service Tokens de ese entorno pueden leer, pero no escribir. Si un secreto cambia después de proponerlo, hay que enviar la propuesta otra vez.

> [!NOTE]
> Esta regla la aplica el servidor, no el cifrado. Protege de errores y de una persona del equipo que actúe sola, no de quien controle el servidor. Quien administra el proyecto puede desactivarla, y queda en la auditoría.

## Comparar entornos

En **Entornos** o en **Secretos**, **Comparar con otro entorno** enseña qué falta en cada uno, qué tiene valores distintos y qué es igual. Desde ahí puedes copiar al otro lo que le falta.

La comparación se hace en tu navegador y necesitas la clave de los dos. Usa los valores tal como se guardaron, sin resolver las [referencias](/docs/secretos/#usar-un-secreto-dentro-de-otro). En la terminal, [`zek diff`](/docs/cli/#comparar-entornos).

## Clonar secretos

**Clonar secretos desde otro entorno** copia todos los de un entorno a otro y los cifra con la clave del destino. Eliges si se omiten o se sobrescriben los que ya existen. Es una copia de ese momento: los cambios posteriores no se propagan.

## Rotar la clave

Rotar genera una clave nueva para el entorno y vuelve a cifrar todos sus secretos, con su historial y su papelera. Ocurre en tu navegador y el equipo conserva el acceso.

Zek lo hace solo cuando [quitas el acceso a alguien](/docs/equipo/#revocar-el-acceso). Hazlo a mano, con **Rotar clave**, si:

- aparece el aviso **Rotación recomendada**, porque se expulsó a alguien que conocía la clave;
- crees que alguien ha podido copiar la clave o un Service Token.

**Los Service Tokens siguen funcionando** sin que tengas que cambiarlos. Si crees que alguien copió uno, marca **Revocar también sus Service Tokens** al rotar. Los que tienen la etiqueta **Se pierde al rotar** se anulan siempre: se crearon con la versión 1.0.

Las [propuestas](#exigir-que-otra-persona-apruebe) abiertas se descartan, porque iban cifradas con la clave anterior.

Rotar cambia la clave con la que Zek cifra, **no los valores**. Si alguien pudo ver una contraseña de base de datos, cámbiala también en la base de datos.

## Eliminar un proyecto

Hay que escribir su nombre. Se borran sus entornos, secretos, historial, claves y Service Tokens para todo el equipo, y no se puede deshacer.
