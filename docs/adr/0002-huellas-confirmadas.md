# 0002. Las claves públicas se confirman a mano y se fijan

**Contexto.** Las claves públicas las reparte el servidor. Si miente, alguien podría cifrar un entorno para un atacante, o aceptar una clave de entorno preparada por él. Que cada cuenta firme su propia clave no lo evita: el servidor puede inventar una cuenta entera.

**Decisión.** La primera vez que una clave pública ajena importa (para darle una clave, aceptar la suya o participar en un quórum), Zek muestra la huella y pide confirmarla. La confirmación se firma y se guarda. Si después cambia, Zek se detiene.

En una invitación, el enlace lleva la huella de quien invita en la parte posterior a `#`, que el navegador no envía. Quien entra comprueba con ella a su anfitrión sin tener que preguntar.

**Consecuencias.**

- Hay un paso manual al añadir a cada persona. Es justo el que da sentido al cifrado de extremo a extremo.
- La seguridad de la invitación depende del canal por el que se envía el enlace. Si alguien lo cambia por el camino, se nota al comparar huellas, no antes.
- Las huellas confirmadas se guardan en el servidor para no repetir el paso en cada equipo. Van firmadas, así que no puede alterarlas. Sí puede borrarlas, y entonces Zek vuelve a preguntar.
