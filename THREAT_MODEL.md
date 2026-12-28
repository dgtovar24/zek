# Modelo de amenazas

Qué protege Zek, frente a quién y dónde acaba esa protección. Los formatos exactos están en el [protocolo criptográfico](docs/zek_crypto_protocol.md).

## Qué se protege

1. **Los secretos:** nombre, valor, etiquetas y comentario. El servidor nunca los ve.
2. **Las claves:** contraseña maestra, MasterKey, claves privadas, claves de entorno, Recovery Kit y la última parte de los Service Tokens. Nunca salen del cliente en claro.
3. **La integridad:** que nadie cambie, mezcle ni retroceda secretos sin que se note.
4. **El rastro:** quién hizo qué y cuándo.

## Lo que el servidor sí sabe

Conviene tenerlo presente al poner nombres:

- Nombres de usuario, organizaciones, proyectos, entornos y Service Tokens, y las descripciones de los proyectos.
- Quién tiene acceso a qué, cuándo entra cada persona, desde qué IP y con qué navegador.
- Cuántos secretos hay, cuánto ocupan, cuántas versiones tienen y cuándo cambian.
- Quién tiene valores personales en cada entorno y cuánto ocupan juntos, pero no cuántos son ni cómo se llaman.
- Quién propone, aprueba o rechaza un cambio y a cuántos secretos afecta. El motivo va cifrado.

## Frente a quién

### Alguien roba la base de datos o una copia

No puede leer ningún secreto. Puede probar contraseñas sin límite contra cada cuenta: cada intento cuesta una derivación de Argon2id con 64 MiB, así que una contraseña larga resiste y una débil no. Por eso la web mide la contraseña al elegirla y no acepta una débil.

Los secretos TOTP están cifrados con `server_secret`, que no está en la base de datos. Las sesiones y los tokens se guardan solo como resumen.

### Alguien controla el servidor

Es la hipótesis de partida. Sigue sin poder leer lo guardado, y esto es lo que pasa si hace trampas:

| Intento | Qué lo impide |
| --- | --- |
| Copiar un secreto de `dev` a `prod`, o cambiarlo de versión | El AAD ata cada bloque a su sitio y a su versión |
| Darte una clave de entorno suya para que cifres con ella | Cada clave va firmada por quien da acceso, y esa persona tiene que estar en tus huellas confirmadas |
| Cambiar la clave pública de alguien | La huella fijada, firmada por ti, deja de coincidir: Zek se detiene y avisa |
| Presentarse como un compañero nuevo | Hay que confirmar la huella a mano. Quien entra por invitación comprueba la de quien le invitó, que viaja en el propio enlace, en la parte que el navegador no envía |
| Devolver una versión antigua | El cliente recuerda la última vista: la web con la pestaña abierta, la CLI en disco, el operador de Kubernetes mientras está en marcha |
| Rebajar Argon2id para adivinar la contraseña | El cliente rechaza parámetros por debajo del mínimo |
| Dar a un Service Token una clave suya al rotar | Cada enlace depende de la clave anterior, que el servidor no tiene |
| Meter un token inventado para que la próxima rotación le dé la clave | La clave del token va firmada por quien lo creó, y se comprueba antes de rotar |
| Cambiar los valores personales de alguien | Van firmados por esa misma persona |
| Colarse en la recuperación por quórum | La clave pública y el número de custodios van firmados por quien la creó |

Lo que **sí** puede hacer:

- **Servir una página web modificada** que robe la contraseña al escribirla. Es el límite de cualquier aplicación cifrada que se carga desde un servidor. La CLI y la [app de escritorio](docs/escritorio.md) no lo tienen: se instalan aparte y no ejecutan nada que venga del servidor. Para lo más delicado, usa una de las dos.
- Negarse a funcionar, borrar datos o esconder que existe una versión nueva a quien nunca la ha visto.
- Cambiar entre sí los nombres de los entornos, porque no van cifrados. La clave de cada uno sigue siendo la suya y la huella de quien la firmó también, pero alguien podría creer que mira `dev` y mirar `prod`.
- **Saltarse la aprobación de cambios** o atribuir una propuesta a otra persona. Que haga falta una segunda persona lo exige el servidor. No le sirve para escribir secretos suyos, porque no tiene la clave, pero sí para aplicar una propuesta que nadie aprobó.
- Entregar a un Service Token un estado antiguo del entorno, completo y coherente. Un programa sin memoria entre ejecuciones no puede saber que hay otro más nuevo.
- Ver el `AuthSecret` cuando alguien inicia sesión y probar contraseñas contra él, al mismo coste que con la base de datos.

### Alguien ataca desde la red

TLS 1.3 obligatorio, sin excepciones en la CLI. Cookies `__Host-`, `HttpOnly` y `SameSite=Strict`, más `Sec-Fetch-Site` y un token por sesión contra CSRF. Límites por IP y por cuenta. Un usuario que no existe responde igual y tarda lo mismo que uno que sí.

### Alguien consigue ejecutar código en la página (XSS)

Sería grave: con la bóveda abierta podría leer lo que ve la persona. La CSP solo permite código del propio servidor, sin `unsafe-inline` ni `unsafe-eval`, y solo permite conexiones a él, de modo que no podría enviar nada fuera directamente. `wasm-unsafe-eval` se limita al proceso aparte que calcula Argon2id. Las claves están en `CryptoKey` no extraíbles siempre que se puede y nada se guarda en el navegador. No se carga nada de terceros.

### Alguien usa tu equipo

- **Un rato con el navegador abierto:** el bloqueo automático borra las claves de la memoria, por defecto a los 15 minutos. Lo copiado se borra del portapapeles, por defecto a los 30 segundos.
- **Con tu usuario del sistema:** puede usar la sesión de la CLI, igual que puede leer tus claves SSH. Ciérrala con `zek logout` o revócala desde la web.
- **Con programas maliciosos instalados o como administrador:** Zek no puede protegerte.

### Un agente de IA en tu equipo

`zek mcp` le da los nombres de los secretos y nada más: ni valores, ni comentarios, ni etiquetas. Los nombres que no son de variable de entorno se omiten, para que nadie los use para darle instrucciones.

Eso **no** impide que lea los valores por otro camino. Si puede ejecutar órdenes con tu usuario, puede lanzar `zek run -- env` o `zek secrets get`, igual que tú. Cómo reducir ese riesgo está en [agentes de IA](docs/mcp.md#lo-que-no-impide).

### Alguien de dentro

- **Sin acceso a un entorno:** no tiene su clave. No depende de que el servidor le diga que no.
- **Que deja el equipo:** al revocarle se rota la clave y se vuelve a cifrar todo. Lo que ya leyó, lo sabe: Zek muestra la lista de secretos que conviene cambiar en su origen. Los Service Tokens que creó se anulan. Los de otras personas siguen valiendo: si pudo copiar alguno, revócalo.
- **Que tuvo la clave y además controla el servidor:** con las dos cosas podría desviar un Service Token hacia una clave suya en la siguiente rotación. Si temes ese caso, anula todos los tokens al rotar.
- **Que administra la organización:** puede gestionar cualquier proyecto, pero no descifra un entorno hasta que alguien con la clave se la da. Queda en la auditoría.
- **Que puede escribir secretos:** puede influir en los programas que los reciben, porque algunas variables de entorno cambian su comportamiento (`NODE_OPTIONS`, `LD_PRELOAD`). Da permiso de escritura con la misma prudencia que acceso al código y, en los entornos delicados, exige que otra persona apruebe los cambios.

### Alguien está en el clúster de Kubernetes

El [operador](docs/kubernetes.md) descifra dentro del clúster y deja los valores en un `Secret`: desde ahí los protege Kubernetes, no Zek. Quien administre el clúster los puede leer, igual que el Service Token. Quien solo pueda crear un `ZekSecret` no puede usar credenciales de otro espacio de nombres, enviar el token a otro servidor, pisar un `Secret` ajeno ni crear credenciales de Kubernetes.

### Alguien altera el registro

Zek solo puede añadir entradas, no cambiarlas, y cada una encadena la anterior. `verify-audit-chain` detecta cambios, huecos y borrados. Quien controle la base de datos por completo podría recalcular toda la cadena: solo se detecta si guardas las cabeceras en otro sitio. Cómo hacerlo está en [operación](docs/operacion.md#auditoría).

### Alguien ataca el proyecto

Dependencias fijadas y sin scripts de instalación, imágenes y acciones fijadas por contenido, análisis en cada cambio y una vez por semana, y [versiones firmadas](docs/verificar.md) con su lista de componentes. La imagen no lleva shell ni gestor de paquetes.

## STRIDE

| Categoría | Ejemplo | Mitigación |
| --- | --- | --- |
| Suplantación | Entrar como otra persona | Argon2id, passkeys o TOTP, límites de intentos, huellas confirmadas |
| Manipulación | Mover un secreto entre entornos | AES-256-GCM con AAD, claves de entorno firmadas |
| Repudio | «Yo no borré eso» | Auditoría encadenada con actor, origen e IP |
| Divulgación | Robo de una copia | Cifrado de extremo a extremo, una clave por entorno |
| Denegación | Saturar el servidor | Límites por IP, cuenta y token, tamaños máximos, memoria acotada en Valkey |
| Elevación | Un lector que escribe | Rol comprobado en cada petición, RLS, `zek_app` sin permisos sobre el esquema, contenedores sin privilegios |

## Riesgos aceptados

Decisiones tomadas a sabiendas. Si alguna no te vale, tenla en cuenta antes de desplegar.

1. **La página la sirve el mismo servidor en el que no se confía.** Ver arriba. Quien use la app de escritorio o la CLI lo evita, pero cada persona elige: el servidor no puede exigirlo, porque también podría mentir sobre eso.
2. **El `AuthSecret` llega al servidor** dentro de TLS. OPAQUE lo evitaría y está previsto para una versión 2 del protocolo.
3. **El límite de intentos por cuenta permite molestar.** Quien conozca un nombre de usuario puede agotarlo y retrasar su entrada un minuto. Sin él, un ataque repartido entre muchas IP no tendría freno.
4. **Las sesiones guardan la IP y el navegador en claro**, para que cada persona reconozca las suyas y pueda cerrarlas.
5. **Borrar un secreto no lo destruye al momento.** Pasa 30 días en la papelera, cifrado, y quien pueda leer el entorno puede verlo. Quien administra puede vaciarla antes. Las copias de seguridad anteriores lo conservan.
6. **La memoria no se puede limpiar del todo.** JavaScript y las cadenas de Go no permiten sobrescribir cada copia. Zek borra lo que controla, desactiva los volcados de memoria de la CLI y acorta el tiempo que las claves están abiertas.
7. **El portapapeles se borra a ciegas si el navegador no deja leerlo.** Puede llevarse algo que copiaste después.
8. **Valkey no guarda nada en disco.** Si se reinicia, hay que volver a iniciar sesión y se olvidan los límites en curso.
9. **`zek_migrator` es superusuario de su PostgreSQL**, pero solo existe en el contenedor que migra y termina. El servidor nunca recibe su contraseña.
10. **Sin tercero de confianza, sin red de seguridad:** quien pierda la contraseña y el Recovery Kit pierde sus claves. La recuperación por quórum cubre a la organización, no a la persona.
11. **Los avisos de renovación dependen de abrir el entorno.** La fecha va cifrada, así que el servidor no puede avisar por su cuenta. La web solo cuenta los entornos que has abierto en esa sesión.
