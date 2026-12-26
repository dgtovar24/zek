# 0006. Auditoría encadenada sin firma

**Contexto.** El registro tiene que servir como prueba, también frente a quien administra la base de datos.

**Decisión.** Cada entrada incluye el resumen de la anterior, por organización, y se escribe en la misma transacción que el cambio. No se firma.

**Por qué no firmar.** La clave tendría que estar en el servidor. Quien controle el servidor también la tendría, así que no añadiría nada frente a ese atacante y daría una falsa seguridad.

**Consecuencias.**

- Cambiar, quitar o insertar una entrada se detecta. Recalcular la cadena entera, no, salvo que alguien guarde las cabeceras fuera. `verify-audit-chain` las muestra para eso.
- Las escrituras de una misma organización se hacen de una en una.
- Si la auditoría falla, el cambio tampoco se guarda.
