---
title: Qué protege y qué no
description: Qué sabe el servidor, qué pasa si lo atacan y dónde acaba la protección de Zek.
---
Zek parte de que el servidor puede caer en malas manos. Esta página dice qué pasa entonces, y también lo que no puede evitar.

> [!WARNING]
> Ninguna auditoría externa ha revisado Zek todavía. Tenlo en cuenta antes de guardar secretos importantes.

## Qué sabe el servidor

| Nunca lo ve | Sí lo sabe |
| --- | --- |
| Nombre, valor, etiquetas, comentario y fecha de renovación de cada secreto | Nombres de usuario, organizaciones, proyectos, entornos y Service Tokens |
| Tu contraseña maestra y tu Recovery Kit | Quién tiene acceso a qué, cuándo entra, desde qué IP y con qué navegador |
| Las claves privadas y las de los entornos | Cuántos secretos hay, cuánto ocupan y cuándo cambian |
| Tus valores personales, cuántos son y cómo se llaman | Que tienes alguno en un entorno y cuánto ocupan juntos |
| El contenido y el motivo de una propuesta | Quién la envía, quién la aprueba y a cuántos secretos afecta |

## Si roban la base de datos

No pueden leer ningún secreto. Sí pueden probar contraseñas maestras sin límite contra cada cuenta. Cada intento es lento a propósito, así que una contraseña larga resiste y una débil no: por eso Zek no acepta contraseñas débiles.

## Si controlan el servidor

Siguen sin poder leer lo guardado, y Zek detecta los engaños más evidentes:

| Intento | Qué lo impide |
| --- | --- |
| Mover un secreto de `dev` a `prod`, o cambiar su versión | Cada bloque está atado a su sitio y a su versión |
| Darte una clave falsa para que cifres con ella | Va firmada por quien da acceso, y su huella tiene que estar entre las que confirmaste |
| Cambiar la clave pública de alguien | Deja de coincidir con su huella: Zek se detiene y avisa |
| Presentarse como un compañero nuevo | Hay que comprobar la huella a mano |
| Dar una clave suya a un Service Token al rotar | El token solo sigue enlaces hechos con la clave anterior, que el servidor no tiene |
| Cambiar tus valores personales | Van firmados por ti |
| Devolver una versión antigua | El cliente recuerda la última que vio: la web, con la pestaña abierta; la CLI, siempre |

Lo que **sí** puede hacer quien controle el servidor:

- **Servir una web modificada** que robe la contraseña al escribirla. Es el límite de cualquier aplicación cifrada que se abre en el navegador. La CLI y la [app de escritorio](/docs/escritorio/) no lo tienen, porque se instalan aparte y no ejecutan nada que venga del servidor: usa una de las dos para lo más delicado.
- **Aplicar una propuesta que nadie aprobó.** Que haga falta otra persona lo exige el servidor, no el cifrado. No puede escribir secretos suyos, porque no tiene la clave.
- Dejar de funcionar, borrar datos u ocultar que hay una versión nueva a quien nunca la vio.
- Cambiar entre sí los nombres de los entornos, que no van cifrados.

## Si alguien usa tu equipo

- **Un rato con el navegador abierto:** la bóveda se bloquea sola y lo copiado se borra del portapapeles.
- **Con tu usuario del sistema:** puede usar tu sesión de la CLI, igual que podría leer tus claves SSH. Ciérrala con `zek logout` o revócala desde la web.
- **Un agente de IA que ejecuta órdenes con tu usuario:** puede leer los valores igual que tú. [Cómo reducir el riesgo](/docs/mcp/#lo-que-no-impide).
- **Con programas maliciosos o permisos de administrador:** Zek no puede protegerte.

## Dentro del equipo

- **Quien no tiene acceso a un entorno** no tiene su clave.
- **Quien se va** pierde el acceso y la clave se rota, pero lo que leyó lo sabe. Cambia esos valores en su origen. Se anulan los Service Tokens que creó; los de otras personas siguen valiendo, así que revoca los que pudo copiar.
- **Quien administra la organización** no lee un entorno hasta que alguien le aprueba la clave, y queda en la auditoría.
- **Quien puede escribir secretos** puede influir en los programas que los reciben: variables como `NODE_OPTIONS` o `LD_PRELOAD` cambian su comportamiento. Da ese permiso con la misma prudencia que acceso al código y, en los entornos delicados, [exige aprobación](/docs/proyectos/#exigir-que-otra-persona-apruebe).

## En Kubernetes

El [operador](/docs/kubernetes/) descifra dentro del clúster y deja los valores en un `Secret`. Desde ahí los protege Kubernetes, no Zek: los puede leer quien administre el clúster.

## Riesgos que conviene conocer

- **Borrar no es inmediato.** Un secreto eliminado pasa 30 días en la papelera, cifrado, y quien pueda leer el entorno puede verlo. Las copias de seguridad anteriores también lo conservan.
- **Sin contraseña ni Recovery Kit no hay vuelta atrás.** No existe un tercero que pueda ayudarte.
- **La memoria no se limpia del todo.** Zek borra las claves que controla, pero ni JavaScript ni Go permiten garantizar cada copia.
- **El portapapeles se vacía a ciegas** si el navegador no deja leerlo. Puede llevarse algo que copiaste después.
- **Quien controle la base de datos por completo** podría rehacer toda la auditoría. Se detecta si [guardas las cabeceras](/docs/operacion/#comprobar-la-auditoría) en otro sitio.

## Avisar de un fallo

No abras una incidencia pública. Usa **Security > Report a vulnerability** en el [repositorio](https://github.com/dgtovar24/zek): el aviso solo lo ven quienes lo mantienen. Cuenta qué has encontrado, en qué versión y cómo reproducirlo, sin incluir secretos reales.

Los detalles exactos del cifrado están en [criptografía](/docs/criptografia/).
