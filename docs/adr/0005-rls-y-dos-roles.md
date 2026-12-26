# 0005. Aislamiento también en PostgreSQL

**Decisión.** Cada consulta filtra por organización, y además Row-Level Security lo repite con `app.current_org_id`, fijado en cada transacción. El servidor usa `zek_app`, que no puede cambiar el esquema ni modificar la auditoría. `zek_migrator` solo existe en el contenedor que migra.

**Por qué.** Una consulta mal escrita es el fallo más habitual en aplicaciones con varios clientes. Así hacen falta dos errores a la vez.

**Consecuencias.**

- Toda lectura necesita una transacción, aunque sea de una fila.
- Las búsquedas previas a conocer la organización tienen políticas propias, solo de lectura, que exigen presentar el resumen o el identificador exacto.
- El servidor no puede aplicar migraciones. Compose arranca antes un contenedor que lo hace y termina.
