---
title: Problemas habituales
description: Qué significan los avisos y errores más comunes y cómo resolverlos.
---
## En la web

### «Falta aprobar tu clave»

Tienes permiso, pero nadie ha cifrado aún la clave para ti. Pide a alguien que ya lea ese entorno, y que sea Admin del proyecto, que [te apruebe](/docs/equipo/#aprobar-a-alguien). Después pulsa **Comprobar estado de nuevo**.

### «No eres miembro de este proyecto»

Administras la organización, pero los secretos están cifrados solo para sus miembros. Añádete en **Miembros y accesos** y espera a que aprueben tu clave.

### «Rotación recomendada»

Se expulsó a alguien que conocía la clave de ese entorno. [Rótala](/docs/proyectos/#rotar-la-clave) y cambia en su origen los secretos que veas en la lista.

### La clave de alguien ha cambiado

La clave pública de esa persona no es la que comprobaste. No le des acceso hasta hablar con ella y con quien administra el servidor: puede ser un ataque.

### Un secreto no supera la comprobación de integridad

Lo que devuelve el servidor no es lo que alguien cifró. Puede que se haya manipulado la base de datos. Avisa a quien administra el servidor y compara con una [copia de seguridad](/docs/operacion/#copias-de-seguridad).

### «Referencia rota»

El valor usa `${{OTRO}}` y ese secreto no existe en el mismo entorno, o se refieren el uno al otro. Corrige el nombre. Mientras tanto, `zek run` no arrancará.

### Una propuesta no se puede aprobar

Algún secreto cambió después de enviarla. Quien la hizo tiene que retirarla y volver a proponerla.

### He borrado un secreto por error

Está en **Más opciones > Papelera** durante 30 días. [Restáuralo](/docs/secretos/#eliminar).

### «Tu red no está autorizada»

La organización limita las IP. Conéctate a la red o a la VPN de tu empresa. Si administras el servidor, mira [más abajo](#nadie-puede-entrar-por-la-lista-de-ip).

## En la CLI

### «Este programa es más antiguo que el servidor de Zek»

Instala la [última CLI](/docs/cli/#instalar). En CI, cambia la versión que descarga por la de tu servidor.

### «el servidor de Zek es más antiguo que este programa»

Hay que [actualizar el servidor](/docs/operacion/#actualizar). Mientras tanto, usa la CLI de su misma versión: están todas en la [página de versiones](https://github.com/dgtovar24/zek/releases).

### El certificado no es de confianza

Pasa con `localhost` y con redes internas, porque el certificado lo crea tu servidor. Pide el archivo de la autoridad a quien lo administra y pásalo con `ZEK_CA_CERT`. Cómo se obtiene está en [certificados](/docs/operacion/#certificados).

### «esta carpeta no está vinculada a ningún proyecto»

Ejecuta `zek init`, o entra en una carpeta que tenga `.zek.json`.

### «tu sesión ha terminado»

Caducó, se revocó o cambiaste la contraseña. Vuelve a entrar con `zek login`.

### «tu cuenta solo tiene passkeys»

La terminal no puede usarlas. Activa también una app autenticadora en [tu cuenta](/docs/cuenta/#segundo-factor).

### «el Service Token no es válido, ha caducado o se ha revocado»

Crea otro. Un token se anula si lo revocas, si caduca, si sale del entorno quien lo creó o si se rotó la clave marcando que se revocaran. Los creados con la versión 1.0 se anulan en la primera rotación.

### «con un Service Token hay que definir también ZEK_SERVER»

La dirección no se toma de `.zek.json`, por seguridad. Define `ZEK_SERVER` junto a `ZEK_TOKEN`.

### «el servidor ha devuelto una versión anterior»

El servidor muestra datos más antiguos que los que ya viste. Es normal si se acaba de restaurar una copia. Confírmalo con quien lo administra y borra el archivo que indica el mensaje. Si nadie ha restaurado nada, trátalo como un incidente.

### «exige que otra persona apruebe los cambios, y un Service Token no puede proponerlos»

Ese entorno [exige aprobación](/docs/proyectos/#exigir-que-otra-persona-apruebe). Haz el cambio con tu cuenta y pide a otra persona que lo apruebe.

### La orden se detiene al preguntar por una huella

`zek` necesita que confirmes quién cifró la clave y no hay una terminal donde preguntar. Ejecuta antes una orden a mano, como `zek secrets list`. En CI usa un [Service Token](/docs/ci-cd/), que no pregunta.

## En el servidor

Ejecuta estas órdenes en `deploy/`.

### El token de arranque caducó

```sh
docker compose exec zek /zek-server bootstrap
```

### Alguien perdió su segundo factor

Primero, que use un código de respaldo. Si no le quedan, comprueba quién es por otra vía y ejecuta:

```sh
docker compose exec zek /zek-server reset-mfa USUARIO
```

No da acceso a sus secretos: sigue haciendo falta la contraseña.

### Alguien olvidó la contraseña

Solo sirve su [Recovery Kit](/docs/cuenta/#si-la-olvidas). Si tampoco lo tiene, sus claves se han perdido. Elimina la cuenta de la organización, invítale con otro nombre de usuario y apruébale los accesos. Nadie más pierde nada.

### El único administrador perdió la contraseña y el Recovery Kit

Los entornos que solo él podía abrir se pierden, salvo que la organización tuviera activada la [recuperación por quórum](/docs/organizacion/#recuperación-por-quórum) y quede otra persona administradora que pueda solicitarla. Por eso conviene tener más de una.

### Nadie puede entrar por la lista de IP

Otra persona administradora puede cambiarla desde una IP permitida. Si no hay ninguna, vacíala desde la base de datos:

```sh
docker compose exec postgres psql -U zek_migrator zek -c "UPDATE organizations SET ip_allowlist = '{}' WHERE name = 'Mi empresa'"
```

### Las redes de Docker chocan con la tuya

Cambia `ZEK_SUBNET` en `.env` por un rango libre y ejecuta:

```sh
docker compose down && docker compose up -d
```

No añadas `--volumes`: borraría los datos.
