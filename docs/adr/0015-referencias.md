# 0015. Las referencias se resuelven en el cliente

**Contexto.** `DATABASE_URL` repite la contraseña que ya está en `DB_PASSWORD`. Al cambiar una se olvida la otra.

**Decisión.** Un valor puede contener `${{NOMBRE}}`. Se guarda tal cual, cifrado, y lo sustituye el cliente al usarlo. Solo se miran secretos del mismo entorno. `$${{NOMBRE}}` escribe el texto literal.

**Alternativas.** `$NOMBRE` y `${NOMBRE}` ya aparecen en contraseñas y en archivos `.env` existentes: cambiarían valores que hoy funcionan. Las referencias a otros entornos permitirían que `dev` arrastrase un valor de `prod` sin que se notase.

**Consecuencias.**

- El servidor no sabe que existen.
- Una referencia rota detiene `zek run`. Es preferible a arrancar con un valor a medias.
- Quien puede escribir un secreto puede componerlo con otros del mismo entorno, que ya podía leer.
- Los clientes anteriores a este cambio entregan el texto sin sustituir.
- La web, la CLI y cualquier cliente nuevo comprueban los mismos [casos](../ref-vectors.json).
