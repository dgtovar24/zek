# 0013. Aprobar cambios es una regla del servidor

**Contexto.** En producción conviene que nadie cambie un secreto a solas, tampoco quien administra.

**Decisión.** Un entorno puede exigir aprobación. El cambio se guarda cifrado como propuesta, lo revisa otra persona que pueda escribir y, al aceptarlo, el servidor lo aplica entero. No hay excepciones para administradores ni para Service Tokens. Activarlo exige que al menos dos personas puedan escribir.

**Alternativas.** Que cada secreto llevase dos firmas lo haría comprobable sin fiarse del servidor. También obligaría a volver a firmar todo al rotar, cuando quien firmó puede que ya no esté. Se deja para una versión 2 del protocolo.

**Consecuencias.**

- Protege de errores y de una persona del equipo que actúa sola. No protege de quien controla el servidor, que podría aplicar una propuesta sin aprobar, aunque no escribir una suya.
- Quien administra puede quitar la exigencia. Queda en la auditoría.
- Rotar la clave descarta las propuestas abiertas, porque iban cifradas con la anterior.
- Una propuesta sobre un secreto que cambió después no se puede aprobar. Hay que rehacerla.
