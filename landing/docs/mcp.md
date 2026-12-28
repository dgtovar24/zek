---
title: Agentes de IA
description: Conectar Claude Code, Cursor o VS Code por MCP para que conozcan los nombres de tus secretos, nunca sus valores.
---
`zek mcp` es un servidor [MCP](https://modelcontextprotocol.io) que enseña a un agente de IA **cómo se llaman** los secretos del proyecto. Así puede escribir código que los use, o avisarte de que falta uno en `prod`, sin recibir ningún valor.

Funciona en tu equipo, dentro de la [CLI](/docs/cli/). No hay que instalar nada más ni tocar el servidor.

## Conectarlo

Antes, en una terminal, entra con `zek login` y ejecuta `zek init` en la carpeta del proyecto.

**Claude Code**, desde esa carpeta:

```sh
claude mcp add zek -- zek mcp
```

**VS Code**, en `.vscode/mcp.json`:

```json
{
  "servers": {
    "zek": { "type": "stdio", "command": "zek", "args": ["mcp"], "cwd": "${workspaceFolder}" }
  }
}
```

**Cursor y otros** que usan `mcpServers`:

```json
{
  "mcpServers": {
    "zek": { "command": "zek", "args": ["mcp", "--dir", "/ruta/al/proyecto"] }
  }
}
```

`--dir` hace falta si el programa no arranca los servidores en la carpeta del proyecto. Si no encuentra `zek`, pon su ruta completa en `command`.

Para que solo vea algunos entornos, repite `--env`: `zek mcp --env dev --env staging`. Sin ella, ve todos los que ves tú.

## Qué puede hacer el agente

| Herramienta | Qué recibe |
| --- | --- |
| `list_environments` | Los entornos, cuál es el de por defecto y cuáles están protegidos |
| `list_secrets` | Nombre, versión y fecha de cada secreto de un entorno |
| `compare_environments` | Qué nombres faltan en cada uno de dos entornos |

Todas son de solo lectura. No puede crear, cambiar ni borrar nada.

## Qué no recibe

- **Valores.**
- **Comentarios y etiquetas**, que a veces contienen pistas sobre el valor.
- **Nombres que no sean de variable de entorno.** Podrían ser frases escritas para manipular al agente. Solo se le dice cuántos hay.

Tampoco puede confirmar la huella de un compañero por ti. Si hace falta, recibe un error y tienes que abrir el entorno una vez en la web o en la terminal.

## Lo que no impide

> [!WARNING]
> Un agente que pueda ejecutar órdenes en tu equipo puede leer los valores sin usar MCP, con `zek run -- env` o `zek secrets get`. Usa tu misma sesión y Zek no puede distinguirlo de ti.

Para reducir el riesgo:

1. **Da al agente un usuario o un contenedor sin tu sesión de Zek** si los secretos son delicados. Es lo único que lo impide de verdad.
2. **No tengas acceso a `prod` con la cuenta que usas junto al agente.** `--env` limita lo que enseña el servidor MCP, no lo que puede abrir tu sesión.
3. **Niega las órdenes que muestran valores.** En Claude Code, en `.claude/settings.json`:

```json
{
  "permissions": {
    "deny": ["Bash(zek secrets get *)", "Bash(zek pull *)"],
    "ask": ["Bash(zek run *)"]
  }
}
```

Esas reglas evitan descuidos, no a un agente decidido: comparan el texto de la orden, y `sh -c 'zek pull'` las esquiva.

No pongas un Service Token en la configuración del agente. Podría leer ese archivo, y el token abre el entorno.

## En la auditoría

Para leer los nombres, `list_secrets` y `compare_environments` descargan y descifran el entorno en tu equipo, así que cada uso cuenta como una lectura tuya. En el CSV que exporta la [auditoría](/docs/organizacion/#auditoría) se distingue en la columna `user_agent`, donde la versión termina en `+mcp`.
