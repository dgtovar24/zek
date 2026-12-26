# 0001. Una clave por entorno, envuelta para cada persona

**Contexto.** El documento del frontend hablaba de una clave por proyecto. El maestro y el de seguridad, de una por entorno.

**Decisión.** Cada entorno tiene su `EnvironmentKey`. Se envuelve por separado para cada persona y quien la envuelve firma el resultado.

**Consecuencias.**

- Sin acceso a `prod` no hay nada que descifrar, aunque el servidor falle o mienta sobre los permisos.
- Dar permiso y dar la clave son dos pasos: el servidor concede el primero, pero solo alguien con la clave puede dar el segundo. Por eso existe el estado «pendiente de aprobación».
- Dar acceso a *n* personas en *m* entornos cuesta *n × m* sobres. Son 92 bytes cada uno, así que no importa.
- Quien administra puede asignarse un entorno, pero no leerlo hasta que otra persona se lo aprueba.
