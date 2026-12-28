# 0011. Los Service Tokens sobreviven a la rotación

**Contexto.** Un token abre el entorno con una clave que solo tiene quien lo usa. Al rotar no se podía volver a envolver para él, así que se anulaba. Sacar a alguien del equipo paraba los despliegues, y eso empuja a no rotar.

**Decisión.** De la clave del token sale también un par X25519, cuya parte pública firma quien lo crea. Quien rota comprueba la firma y deja un enlace que lleva de la clave anterior a la nueva. Para abrirlo hacen falta la clave del token **y** la anterior. El token sigue los enlaces en orden. Su texto no cambia de formato.

**Alternativas.** Envolver sin más la clave nueva para la pública del token sería más corto, pero esa pública también la conoce el servidor: podría envolver una clave suya y el token no lo notaría. Firmar cada enlace obligaría al token a saber en quién confiar, y no tiene huellas fijadas.

**Consecuencias.**

- Se anulan los tokens que creó la persona a la que se saca. Los de otras personas no, aunque pudiera haber copiado alguno: al rotar se pueden anular todos.
- Si quien rota no puede comprobar la firma de un token, ese token se anula.
- Quien tuvo la clave anterior y además controla el servidor podría desviar un token. Está en el [modelo de amenazas](../../THREAT_MODEL.md#alguien-de-dentro).
- Cada rotación añade un enlace de unos 100 bytes por token. Como caducan en un año, la cadena no crece sin fin.
