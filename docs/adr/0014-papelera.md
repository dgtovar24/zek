# 0014. Borrar es apartar 30 días

**Contexto.** Borrar un secreto lo eliminaba con todo su historial. Un error en producción no tenía arreglo sin una copia de seguridad.

**Decisión.** Borrar lo aparta 30 días. Quien puede escribir lo restaura, quien administra puede eliminarlo antes y el servidor elimina lo caducado cada hora.

**Consecuencias.**

- Lo que hay en la papelera se vuelve a cifrar al rotar. Si no, quien pierde el acceso podría seguir leyéndolo.
- Quien puede leer el entorno puede leer también su papelera.
- El servidor no conoce los nombres, así que es el cliente quien avisa si al restaurar habría dos secretos iguales.
- El plazo es fijo. Si hace falta otro, será una opción de la organización.
