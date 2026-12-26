# 0009. Versiones firmadas sin claves propias

**Decisión.** GitHub Actions compila y firma con Sigstore, que certifica la identidad del flujo de trabajo. Las herramientas externas se instalan con `go install` a una versión fija o como imagen fijada por contenido. Solo se usan acciones de GitHub, fijadas por *commit*.

**Por qué.** Una clave de firma guardada como secreto es otra cosa que alguien puede robar. Y una acción de terceros con una etiqueta movible puede cambiar sin avisar, como ya ha pasado con analizadores de seguridad conocidos.

**Consecuencias.**

- La confianza recae en GitHub y en el registro público de Sigstore.
- El nombre del repositorio aparece en ese registro.
- Compilar las herramientas alarga cada ejecución unos minutos.
- CodeQL solo se ejecuta cuando el repositorio es público, que es cuando GitHub lo ofrece gratis.
