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
| Valor | Hasta 200 KB. Admite varias líneas, como un certificado |
| Entornos donde aplicarlo | Puedes guardar el mismo valor en varios a la vez |
| Etiquetas | Para agrupar y filtrar. Hasta 20 |
| Comentario | Una nota para el equipo |

La clave, el valor, las etiquetas y el comentario se cifran juntos. El servidor no conoce ninguno.

## Importar un .env

Pulsa **Importar .env** y elige el archivo, arrástralo o pega su contenido. Admite hasta 1 MB y 1000 secretos cada vez.

Antes de guardar ves qué claves son nuevas y cuáles cambian, y eliges si **sobrescribir** las que ya existen u **omitirlas**. Si alguna línea no se entiende, se indica cuál y esa no se importa. El [formato admitido](/docs/cli/#formato-del-archivo-env) es el mismo que en la CLI.

## Ver, copiar y buscar

- **Ver** y **copiar** son acciones separadas: puedes copiar un valor sin enseñarlo en pantalla.
- Lo copiado se borra del portapapeles a los 30 segundos. Puedes cambiarlo en [tu cuenta](/docs/cuenta/#preferencias-de-seguridad).
- **Filtrar por nombre o etiqueta** busca en el entorno abierto.
- `Ctrl K`, o `⌘ K` en Mac, busca en todos los proyectos. Las claves aparecen cuando ya has abierto su entorno, porque hasta entonces están cifradas. Los valores no se buscan.

## Historial y restaurar

Abre un secreto para ver sus versiones, con quién hizo cada cambio y cuándo.

![Historial de versiones de un secreto](/img/docs/historial.webp)

**Restaurar** una versión no borra nada: crea otra nueva con el valor de entonces, y el actual queda en el historial.

## Varios a la vez

Marca varios secretos y aparece una barra con tres acciones: **copiar a otro entorno**, **añadir etiqueta** y **eliminar**. Al copiar, cada valor se vuelve a cifrar con la clave del entorno de destino.

## Eliminar

> [!WARNING]
> Eliminar un secreto borra también su historial. No se puede deshacer.

## Exportar

**Exportar .env** descarga el entorno en claro. A partir de ahí Zek no puede proteger ese archivo, así que bórralo cuando termines. Para ejecutar una aplicación no hace falta: usa [`zek run`](/docs/cli/#ejecutar-un-programa).

## Si dos personas cambian lo mismo

Cada cambio indica qué versión sustituye. Si alguien se te adelantó, Zek no guarda nada y te avisa para que recargues. Nadie pisa el trabajo de otra persona sin saberlo.
