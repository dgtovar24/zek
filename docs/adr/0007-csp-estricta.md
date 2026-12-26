# 0007. CSP sin excepciones para el documento

**Contexto.** MUI inyecta estilos y Argon2id necesita WebAssembly. Lo habitual es abrir la CSP con `unsafe-inline` y `wasm-unsafe-eval`.

**Decisión.**

- El servidor genera un `nonce` por petición y Emotion lo usa. No hay `unsafe-inline`.
- Argon2id corre en un Worker. Un Worker se rige por la CSP de su propia respuesta, así que `wasm-unsafe-eval` va solo en los archivos estáticos y la página no lo tiene. Es más estricto que la cabecera que proponía la especificación.
- Tipografías e iconos van dentro de la aplicación.

**Consecuencias.**

- Un `style` en línea no funciona. Los estilos se hacen con MUI.
- La página no se puede guardar en caché, porque cada una lleva su `nonce`. Pesa menos de 1 KiB; lo demás sí se guarda.
- Las pruebas de extremo a extremo fallan si el navegador intenta contactar con cualquier otro origen.
