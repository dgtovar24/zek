# 0004. Sesiones opacas en Valkey, no JWT

**Decisión.** Una sesión es un número aleatorio de 256 bits. Valkey guarda su SHA-256 y los datos. Sin disco y con `noeviction`.

**Por qué.** Revocar tiene que ser inmediato, y un JWT vale hasta que caduca. Consultar Valkey en cada petición cuesta menos de un milisegundo.

**Consecuencias.**

- Si Valkey se reinicia, todo el mundo vuelve a entrar. Se acepta a cambio de que no quede ninguna sesión en un disco.
- Si se llena, Zek rechaza entradas. Con otra política podría desalojar la marca de que un código TOTP ya se usó.
- La cookie de la web y el token de la CLI no son intercambiables, así que robar uno no sirve para saltarse el CSRF con el otro.
