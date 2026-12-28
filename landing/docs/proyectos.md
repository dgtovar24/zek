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
- **Eliminar.** Borra sus secretos, su historial y sus Service Tokens. No se puede deshacer.

## Clonar secretos

**Clonar secretos desde otro entorno** copia todos los de un entorno a otro y los cifra con la clave del destino. Eliges si se omiten o se sobrescriben los que ya existen. Es una copia de ese momento: los cambios posteriores no se propagan.

## Rotar la clave

Rotar genera una clave nueva para el entorno y vuelve a cifrar todos sus secretos, con su historial. Ocurre en tu navegador y el equipo conserva el acceso.

Zek lo hace solo cuando [quitas el acceso a alguien](/docs/equipo/#revocar-el-acceso). Hazlo a mano, con **Rotar clave**, si:

- aparece el aviso **Rotación recomendada**, porque se expulsó a alguien que conocía la clave;
- crees que se ha filtrado un Service Token.

> [!WARNING]
> Rotar anula los Service Tokens de ese entorno. Tendrás que generar otros y cambiarlos donde se usen.

Rotar cambia la clave con la que Zek cifra, **no los valores**. Si alguien pudo ver una contraseña de base de datos, cámbiala también en la base de datos.

## Eliminar un proyecto

Hay que escribir su nombre. Se borran sus entornos, secretos, historial, claves y Service Tokens para todo el equipo, y no se puede deshacer.
