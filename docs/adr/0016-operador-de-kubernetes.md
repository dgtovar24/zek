# 0016. El operador de Kubernetes descifra en el clúster y es un módulo aparte

**Decisión.** `cli/operator` es un tercer módulo de Go que usa la criptografía y la bóveda de la CLI con un `replace` al directorio de al lado. Se autentica con un Service Token, descifra en su memoria y escribe un `Secret` normal. La dirección del servidor va en el mismo `Secret` que el token, no en el `ZekSecret`.

**Por qué.**

- Una tercera copia de la criptografía sería una más que mantener igual. Como módulo aparte, las dependencias de Kubernetes no llegan a quien instala la CLI.
- El operador solo necesita leer un entorno, justo lo que da un Service Token.
- Quien edita un `ZekSecret` puede no tener permiso para leer secretos. Si pudiera cambiar el servidor, el operador enviaría allí la credencial. Es la misma razón por la que la CLI no toma el servidor de `.zek.json` cuando usa un token.
- Preguntar cada minuto anotaría 1440 lecturas al día por recurso y la auditoría dejaría de servir. `GET /token/environment` devuelve un `ETag` y contesta `304`, sin anotar nada, a quien ya tiene esa respuesta.

**Consecuencias.**

- Los valores acaban en un `Secret`, que protege Kubernetes y no Zek. Lo explica [la guía](../kubernetes.md#qué-protege-y-qué-no).
- El operador necesita leer y escribir los `Secret` de los espacios de nombres que atiende.
- La protección contra versiones antiguas vive en memoria: al reiniciarse, el operador parte de lo que diga el servidor.
- El módulo no se puede instalar con `go install`: se publica como imagen.
- El grupo de la API es `zek.dgtovar24.github.io`, un dominio que ya controla el proyecto. Cambiarlo obligaría a recrear los recursos, así que habría que hacerlo antes de una versión estable.
