# 0008. La CLI es otro módulo y repite la criptografía

**Decisión.** `backend` y `cli` son módulos de Go distintos. El servidor no contiene código para descifrar: solo comprueba firmas. La CLI y la web implementan lo mismo por separado y comparten vectores.

**Por qué.** Que el servidor ni siquiera incluya la función de descifrar hace fácil comprobar la promesa principal de Zek. Además, la CLI se instala sin arrastrar las dependencias del servidor.

**Consecuencias.**

- Hay dos implementaciones que mantener. Los vectores y una prueba de extremo a extremo («la web y la CLI cifran igual») avisan si se separan.
- El formato `.env` también está dos veces, con sus propios casos compartidos.
- Para `go install` hace falta una etiqueta `cli/vX.Y.Z` además de `vX.Y.Z`.
