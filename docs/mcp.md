# Zek para agentes de IA (MCP)

`zek mcp` es un servidor [MCP](https://modelcontextprotocol.io) que enseña a un agente de IA **cómo se llaman** los secretos del proyecto. Así puede escribir código que los use, o avisarte de que falta uno en `prod`, sin ver ningún valor.

Funciona en tu equipo, dentro de la CLI. El servidor de Zek no cambia ni se entera de nada nuevo.

## Configurarlo

Antes, en una terminal: `zek login` y, en la carpeta del proyecto, `zek init`.

**Claude Code**, desde la carpeta del proyecto:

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

**Cursor y otros clientes** que usan `mcpServers`:

```json
{
  "mcpServers": {
    "zek": { "command": "zek", "args": ["mcp", "--dir", "/ruta/al/proyecto"] }
  }
}
```

`--dir` hace falta si el cliente no arranca los servidores en la carpeta del proyecto. Si no encuentra `zek`, pon su ruta completa en `command`.

Para que el agente solo vea algunos entornos, repite `--env`: `zek mcp --env dev --env staging`. Sin ella, ve todos los que ves tú.

## Qué puede hacer el agente

| Herramienta | Devuelve |
| --- | --- |
| `list_environments` | Los entornos del proyecto, cuál es el de por defecto y cuáles están protegidos |
| `list_secrets` | Nombre, versión y fecha de cada secreto de un entorno |
| `compare_environments` | Qué nombres faltan en cada uno de dos entornos |

Todas son de solo lectura. No hay ninguna para crear, cambiar o borrar.

## Lo que no ve

- **Valores.** Los tipos con los que responde el servidor no tienen dónde ponerlos.
- **Comentarios y etiquetas.** Los escribe cualquiera y a veces contienen pistas sobre el valor.
- **Nombres que no son de variable de entorno.** Podrían ser frases escritas para manipular al agente. Solo se dice cuántos hay.

El agente tampoco puede confirmar la huella de un compañero por ti. Si hace falta, recibe un error y tienes que abrir el entorno una vez en la web o en la terminal.

## Lo que no impide

**Un agente que pueda ejecutar órdenes en tu equipo puede leer los valores sin usar MCP**, con `zek run -- env` o `zek secrets get`. Usa tu misma sesión, y Zek no puede distinguirlo de ti. El servidor MCP le pide que no lo haga, pero eso es una petición, no una barrera.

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

   Evita descuidos, no a un agente decidido: esas reglas comparan el texto de la orden, y `sh -c 'zek pull'` las esquiva.

No pongas un Service Token en la configuración del agente: ese archivo lo puede leer él, y el token abre el entorno.

## En la auditoría

`list_secrets` y `compare_environments` descargan y descifran el entorno entero en tu equipo para leer los nombres, así que cada uso queda registrado como una lectura tuya. Se distingue en la columna `user_agent` del CSV que exporta la auditoría, donde la versión de la CLI termina en `+mcp`: `zek-cli/1.0.0+mcp`. `list_environments` no lee secretos.
