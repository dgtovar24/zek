# 0012. Los valores personales, en un bloque por persona

**Contexto.** Cada persona necesita cambiar algún valor en su equipo, como la base de datos local. Sin sitio para ello acaba en un `.env` suelto o, peor, en el valor de todos.

**Decisión.** Un solo bloque por persona y entorno, cifrado para su clave pública y firmado por ella. `zek run` lo aplica sobre los valores del equipo y lo dice.

**Alternativas.** Una fila por valor permitiría guardar uno sin enviar los demás, pero el servidor sabría cuántos tiene cada persona y cuáles cambia. Cifrarlos con la clave del entorno los dejaría a la vista del resto del equipo.

**Consecuencias.**

- Rotar la clave del entorno no los toca.
- Si se guardan desde dos sitios a la vez, el segundo falla y hay que repetirlo.
- Quien pierde sus claves pierde también estos valores. La recuperación por quórum no los cubre.
- Los Service Tokens no los usan nunca.
- `zek secrets get` y `zek pull` no los incluyen salvo que se pida.
