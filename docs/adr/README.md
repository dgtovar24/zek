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
| [0011](0011-tokens-que-sobreviven.md) | Los Service Tokens sobreviven a la rotación |
| [0012](0012-valores-personales.md) | Los valores personales, en un bloque por persona |
| [0013](0013-aprobaciones.md) | Aprobar cambios es una regla del servidor |
| [0014](0014-papelera.md) | Borrar es apartar 30 días |
| [0015](0015-referencias.md) | Las referencias se resuelven en el cliente |
| [0016](0016-operador-de-kubernetes.md) | El operador de Kubernetes descifra en el clúster y es un módulo aparte |
| [0017](0017-app-de-escritorio.md) | La app de escritorio lleva la web dentro |

Para añadir una, copia la estructura de cualquiera: contexto, decisión y consecuencias.
