# Decisiones de arquitectura

Cada archivo recoge una decisión: qué se eligió, por qué y qué cuesta. Si una deja de valer, no se borra: se escribe otra que la sustituye.

| N.º | Decisión |
| --- | --- |
| [0001](0001-una-clave-por-entorno.md) | Una clave por entorno, envuelta para cada persona |
| [0002](0002-huellas-confirmadas.md) | Las claves públicas se confirman a mano y se fijan |
| [0003](0003-rotacion-completa.md) | Revocar vuelve a cifrar todo, en una transacción |
| [0004](0004-sesiones-opacas.md) | Sesiones opacas en Valkey, no JWT |
| [0005](0005-rls-y-dos-roles.md) | Aislamiento también en PostgreSQL |
| [0006](0006-auditoria-encadenada.md) | Auditoría encadenada sin firma |
| [0007](0007-csp-estricta.md) | CSP sin excepciones para el documento |
| [0008](0008-cli-independiente.md) | La CLI es otro módulo y repite la criptografía |
| [0009](0009-publicacion-firmada.md) | Versiones firmadas sin claves propias |
| [0010](0010-diferencias-con-las-especificaciones.md) | Dónde se aparta el código de los documentos de partida |
| [0011](0011-operador-de-kubernetes.md) | El operador de Kubernetes descifra en el clúster y es un módulo aparte |

Para añadir una, copia la estructura de cualquiera: contexto, decisión y consecuencias.
