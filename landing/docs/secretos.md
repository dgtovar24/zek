---
title: Secretos
description: Crear, importar, editar, copiar, restaurar y exportar secretos desde la web.
---
Entra en un proyecto y abre **Secretos**. Arriba están los entornos; debajo, los secretos del que tengas elegido, con el valor oculto.

![Secretos de un entorno, con los valores ocultos](/img/docs/secretos.webp)

## Crear uno

Pulsa **Nuevo secreto** y rellena:

| Campo | Detalles |
| --- | --- |
| Clave | Mayúsculas, números y guiones bajos, sin empezar por un número: `DATABASE_URL`. Hasta 256 caracteres |
| Valor | Hasta 200 KB. Admite varias líneas, como un certificado, y [otros secretos](#usar-un-secreto-dentro-de-otro) del entorno |
| Entornos donde aplicarlo | Puedes guardar el mismo valor en varios a la vez |
| Etiquetas | Para agrupar y filtrar. Hasta 20 |
| Comentario | Una nota para el equipo |
| Renovar antes del | Opcional. Zek [avisa](#fecha-de-renovación) dos semanas antes |

La clave, el valor, las etiquetas, el comentario y la fecha se cifran juntos. El servidor no conoce ninguno.

## Importar un .env

Pulsa **Importar .env** y elige el archivo, arrástralo o pega su contenido. Admite hasta 1 MB y 1000 secretos cada vez.

Antes de guardar ves qué claves son nuevas y cuáles cambian, y eliges si **sobrescribir** las que ya existen u **omitirlas**. Si alguna línea no se entiende, se indica cuál y esa no se importa. El [formato admitido](/docs/cli/#formato-del-archivo-env) es el mismo que en la CLI.

## Ver, copiar y buscar

- **Ver** y **copiar** son acciones separadas: puedes copiar un valor sin enseñarlo en pantalla.
- Lo copiado se borra del portapapeles a los 30 segundos. Puedes cambiarlo en [tu cuenta](/docs/cuenta/#preferencias-de-seguridad).
- **Filtrar por nombre o etiqueta** busca en el entorno abierto.
- `Ctrl K`, o `⌘ K` en Mac, busca en todos los proyectos. Las claves aparecen cuando ya has abierto su entorno, porque hasta entonces están cifradas. Los valores no se buscan.

## Valores solo para ti

Quizá necesitas otra `DATABASE_URL` en tu equipo, sin cambiar la de los demás. Abre el secreto y pulsa **Poner un valor mío**. En **Más opciones > Mis valores personales** los ves todos y puedes añadir claves que solo uses tú.

- Sustituyen a los del equipo en `zek run`, cuando lo ejecutas con tu cuenta. Los Service Tokens no los usan nunca.
- Van cifrados para ti: nadie más puede leerlos, tampoco quien administra. El servidor solo sabe que tienes alguno.
- Al quitarlos no pasan por la papelera. También se borran si sales del proyecto.
- Si pierdes tus claves, los pierdes. La [recuperación por quórum](/docs/organizacion/#recuperación-por-quórum) no los cubre.

## Usar un secreto dentro de otro

Escribe `${{NOMBRE}}` dentro de un valor y se sustituirá por el de ese secreto. Así la contraseña está en un solo sitio:

```text
DB_PASSWORD   = s3cr3t0
DATABASE_URL  = postgres://app:${{DB_PASSWORD}}@db:5432/tienda
```

![Un secreto con una referencia y su resultado](/img/docs/referencia.webp)

- Solo funciona entre secretos del **mismo entorno**.
- Quien recibe el valor lo recibe completo: `zek run`, `zek pull`, la exportación y el botón de copiar.
- Si una referencia no existe o da vueltas sobre sí misma, la web muestra **Referencia rota** y `zek run` no arranca el programa.
- Para escribir el texto tal cual, sin sustituir, usa `$${{NOMBRE}}`.

## Fecha de renovación

Si un secreto caduca, pon la fecha en **Renovar antes del**. Desde dos semanas antes aparece marcado en la lista y en tus avisos.

La fecha va cifrada, así que el servidor no puede avisar por su cuenta: la web solo cuenta los entornos que has abierto en esa sesión. Al cambiar el valor, acuérdate de poner la fecha nueva.

## Historial y restaurar

Abre un secreto para ver sus versiones, con quién hizo cada cambio y cuándo.

![Historial de versiones de un secreto](/img/docs/historial.webp)

**Restaurar** una versión no borra nada: crea otra nueva con el valor de entonces, y el actual queda en el historial.

## Varios a la vez

Marca varios secretos y aparece una barra con tres acciones: **copiar a otro entorno**, **añadir etiqueta** y **eliminar**. Al copiar, cada valor se vuelve a cifrar con la clave del entorno de destino.

## Eliminar

Un secreto eliminado pasa a la **papelera** con su historial y los programas dejan de recibirlo. A los 30 días desaparece.

En **Más opciones > Papelera**, quien puede escribir en el entorno puede **restaurarlo**. Si ya hay otro con el mismo nombre, antes hay que eliminarlo o cambiarle el nombre.

> [!NOTE]
> Quien puede leer el entorno puede ver también su papelera. Si un secreto no debe seguir ahí, un Admin puede **borrarlo para siempre**. Aun así seguirá en las copias de seguridad anteriores: si se ha filtrado, cámbialo en su origen.

## Exportar

**Exportar .env** descarga el entorno en claro. A partir de ahí Zek no puede proteger ese archivo, así que bórralo cuando termines. Para ejecutar una aplicación no hace falta: usa [`zek run`](/docs/cli/#ejecutar-un-programa).

## Si dos personas cambian lo mismo

Cada cambio indica qué versión sustituye. Si alguien se te adelantó, Zek no guarda nada y te avisa para que recargues. Nadie pisa el trabajo de otra persona sin saberlo.
