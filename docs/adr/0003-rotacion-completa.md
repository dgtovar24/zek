# 0003. Revocar vuelve a cifrar todo, en una transacción

**Contexto.** Quien pierde el acceso pudo guardar la clave del entorno. Bastaría con cifrar con una nueva solo lo que cambie después, pero el historial seguiría abierto con la antigua.

**Decisión.** Al rotar se vuelven a cifrar todas las versiones de todos los secretos. El cliente lo prepara y lo envía de una vez. El servidor bloquea el entorno, comprueba que no falta ningún secreto ni ninguna persona y lo cambia todo, o nada.

**Consecuencias.**

- Nunca hay dos claves vigentes ni un entorno a medias.
- El tamaño está limitado a 64 MiB por petición. Para un entorno normal sobra. Uno enorme habría que dividirlo.
- Si alguien guarda un secreto mientras tanto, la rotación se rechaza y se repite.
- Los Service Tokens se anulaban. Lo cambió el [ADR 0011](0011-tokens-que-sobreviven.md).
- Rotar la clave no cambia los secretos. Zek enseña la lista de los que esa persona pudo leer para cambiarlos en su origen.
