---
title: Ideas básicas
description: Organizaciones, proyectos, entornos, claves, huellas y Recovery Kit, explicados sin criptografía.
---
Con estas ideas se entiende el resto de la documentación.

## Organización, proyecto y entorno

```text
Organización        tu empresa o equipo
└── Proyecto        una aplicación: «Tienda»
    ├── dev         DATABASE_URL, STRIPE_KEY…
    ├── staging
    └── prod
```

- La **organización** reúne a las personas y fija las políticas de seguridad.
- El **proyecto** agrupa los secretos de una aplicación.
- El **entorno** es donde viven los secretos. Cada uno tiene los suyos y **su propia clave**.

## Una clave por entorno

Cada entorno se cifra con una clave distinta, que el servidor no conoce. Tener acceso a `dev` no permite descifrar `prod`, aunque tuvieras la base de datos delante: no es una regla que el servidor aplica, es que no tienes la clave.

De ahí salen dos comportamientos que sorprenden al principio:

- **Tener permiso no basta para leer.** Cuando alguien entra en un entorno, una persona que ya tiene la clave debe cifrarla para esa persona. Mientras tanto aparece como «Pendiente de cifrado». Es la [aprobación](/docs/equipo/#aprobar-a-alguien).
- **Quitar el acceso obliga a cambiar la clave.** Quien se va podría haberla guardado, así que Zek genera otra y vuelve a cifrar el entorno. Es la [rotación](/docs/proyectos/#rotar-la-clave).

## Contraseña maestra y bóveda

Tu **contraseña maestra** abre tus claves. Se queda en tu equipo: el servidor recibe solo una prueba derivada de ella, que no sirve para descifrar.

Tus claves abiertas forman la **bóveda**. En la web viven solo en la memoria de la pestaña y se bloquean solas tras un rato sin actividad. Una sesión abierta con la bóveda bloqueada no puede leer nada.

## Recovery Kit

Es un código que empieza por `ZEK-RK-` y que recibes al crear la cuenta. Sirve para poner una contraseña maestra nueva si olvidas la tuya. Guárdalo en papel o fuera de línea: quien lo tenga y sepa tu usuario puede entrar en tu cuenta.

## Huella

Tu **huella** son seis grupos de cinco cifras que identifican tu clave pública. No es secreta.

Sirve para que nadie, ni siquiera un servidor manipulado, se haga pasar por ti. Cuando alguien te va a dar acceso, te pide que le leas la tuya, en persona o por llamada, y comprueba que es la que ve en su pantalla. Encuentras la tuya en **Claves y recuperación**, o con `zek status`.

## Service Token

Una credencial para programas, no para personas. Da acceso a **un solo entorno**, caduca siempre y se puede revocar en cualquier momento. Es lo que se usa en [CI/CD](/docs/ci-cd/).

## Entorno protegido

Un entorno marcado para pedir confirmación: antes de cambiar o borrar algo hay que escribir su identificador. Production lo está de serie. Evita despistes; no cambia quién puede leer. Para que además lo revise otra persona, [exige aprobación](/docs/proyectos/#exigir-que-otra-persona-apruebe).

## Valor personal

Un valor que solo ves y usas tú, como la dirección de tu base de datos local. [Sustituye al del equipo](/docs/secretos/#valores-solo-para-ti) cuando ejecutas algo con tu cuenta.
