# 0010. Dónde se aparta el código de los documentos de partida

Si los documentos se contradicen, mandan el maestro y el de seguridad sobre el del frontend. Estas son las diferencias que quedan, todas a propósito.

| Documento | Dice | Zek hace | Por qué |
| --- | --- | --- | --- |
| Frontend | Correo como identificador | Nombre de usuario | No hay correos en el resto del diseño |
| Frontend | Una clave por proyecto | Una por entorno | [0001](0001-una-clave-por-entorno.md) |
| Frontend | Tokens «Sin expiración» | Un año como máximo | El de seguridad exige que caduquen |
| Seguridad | Huella de `SHA-256(public_key ‖ username)` | Incluye las dos claves públicas | Si no, el servidor podría cambiar la de firma sin que se notase |
| Seguridad | La sesión guarda resúmenes de IP y navegador | Los guarda en claro, solo en memoria | Para que cada persona reconozca sus sesiones |
| Seguridad | `wasm-unsafe-eval` en la página | Solo en el Worker | [0007](0007-csp-estricta.md) |
| Seguridad | 5 intentos por minuto y espera creciente por cuenta y por IP | 10 por cuenta y 20 por IP cada minuto. La espera creciente (de 30 s a 15 min desde el quinto fallo) se aplica a la pareja cuenta e IP | Si dependiera solo de la cuenta, cualquiera podría dejar fuera a otra persona |
| Seguridad | Cadena de auditoría con seis campos | Incluye todos, con su longitud | Ningún campo queda sin cubrir ni se puede correr de sitio |
| Maestro | Limpiar memoria | Hasta donde permite cada lenguaje | Ver los [riesgos aceptados](../../THREAT_MODEL.md#riesgos-aceptados) |
