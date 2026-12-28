import { spawn, spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createInterface } from 'node:readline';
import { ANA, expect, secret, test } from './zek';

const url = process.env.ZEK_E2E_URL ?? '';
const web = secret('escrito en la web ñ "€"');
const cli = secret('escrito en la CLI\ncon dos líneas');

test('la web y la CLI cifran igual', async ({ ana }) => {
  const dir = mkdtempSync(join(tmpdir(), 'zek-e2e-'));
  test.info().annotations.push({ type: 'carpeta', description: dir });
  const zek = (args: string[], { env = {}, input = '' }: { env?: Record<string, string>; input?: string } = {}) => {
    const r = spawnSync(process.env.ZEK_E2E_CLI ?? 'zek', args, {
      cwd: dir, input, encoding: 'utf8', env: { PATH: process.env.PATH ?? '', XDG_CONFIG_HOME: join(dir, 'config'), ZEK_KEYRING: 'file', ...env },
    });
    return { code: r.status, out: r.stdout, err: r.stderr };
  };

  await ana.createProject('Terminal');
  await ana.importEnv(`WEB='${web}'\n`);

  await test.step('con la cuenta', async () => {
    expect(zek(['login', url, '-u', 'ana', '--password-stdin'], { input: 'no es esta contraseña' }).code).toBe(1);
    expect(zek(['login', url, '-u', 'ana', '--password-stdin'], { input: ANA.password })).toMatchObject({ code: 0 });
    expect(zek(['init', '--project', 'terminal'])).toMatchObject({ code: 0 });
    expect(JSON.parse(readFileSync(join(dir, '.zek.json'), 'utf8'))).toMatchObject({ server: url, project: 'Terminal', environment: 'dev' });

    expect(zek(['secrets', 'get', 'WEB']).out).toBe(web);
    expect(zek(['secrets', 'set', 'CLI'], { input: `${cli}\n` })).toMatchObject({ code: 0 });
    await ana.link('Entornos').click();
    await ana.page.reload();
    await ana.unlock();
    await ana.link('Secretos').click();
    await ana.expectValue('CLI', 'escrito en la CLI');

    const run = zek(['run', '--', 'sh', '-c', 'printf %s "$WEB|$CLI"; exit 3']);
    expect(run).toMatchObject({ code: 3, out: `${web}|${cli}` });

    writeFileSync(join(dir, 'x.env'), `NUEVA=1\nWEB='${web}'\n`);
    expect(zek(['push', 'x.env', '--prune', '--yes']).err).toContain('1 creado, 1 a la papelera');
    expect(zek(['push', 'x.env', '--env', 'prod', '--yes'])).toMatchObject({ code: 1 }); // protegido
    expect(zek(['push', 'x.env', '--env', 'prod', '--confirm', 'prod'])).toMatchObject({ code: 0 });
  });

  await test.step('un agente de IA ve los nombres, pero no los valores', async () => {
    const mcp = spawn(process.env.ZEK_E2E_CLI ?? 'zek', ['mcp', '--env', 'dev'], {
      cwd: dir, stdio: ['pipe', 'pipe', 'inherit'], env: { PATH: process.env.PATH ?? '', XDG_CONFIG_HOME: join(dir, 'config'), ZEK_KEYRING: 'file' },
    });
    const lines = createInterface({ input: mcp.stdout })[Symbol.asyncIterator]();
    let seen = '';
    const send = (message: object) => mcp.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', ...message })}\n`);
    const call = async (method: string, params: object) => {
      send({ id: 1, method, params });
      const line = String((await lines.next()).value);
      seen += line;
      return line;
    };
    await call('initialize', { protocolVersion: '2025-06-18', capabilities: {}, clientInfo: { name: 'e2e', version: '1' } });
    send({ method: 'notifications/initialized' });
    const names = await call('tools/call', { name: 'list_secrets', arguments: {} });
    expect(names).toContain('"name":"NUEVA"');
    expect(names).toContain('"name":"WEB"');
    expect(await call('tools/call', { name: 'list_secrets', arguments: { environment: 'prod' } })).toContain('no da acceso a «prod»');
    expect(seen).not.toContain('escrito en la web');
    const closed = new Promise((resolve) => mcp.once('close', resolve));
    mcp.stdin.end();
    expect(await closed).toBe(0);
  });

  await test.step('con un Service Token creado en la web', async () => {
    await ana.link('Service Tokens y CLI').click();
    await ana.main().getByRole('button', { name: 'Generar Service Token' }).first().click();
    await ana.field('Nombre').fill('CI');
    await ana.button('Generar token').click();
    const token = await ana.page.getByTestId('token').innerText();
    secret(token.split('.')[2] ?? ''); // la clave del token nunca viaja
    await ana.button('Entendido, cerrar').click();
    writeFileSync(join(dir, 'token'), `${token}\n`, { mode: 0o600 });

    const env = { ZEK_SERVER: url, ZEK_TOKEN: token };
    expect(zek(['run', '--', 'sh', '-c', 'printf %s "$NUEVA$ZEK_TOKEN"'], { env })).toMatchObject({ code: 0, out: '1' });
    expect(zek(['run', '-q', '--', 'sh', '-c', 'printf %s "$WEB"'], { env: { ZEK_SERVER: url, ZEK_TOKEN_FILE: join(dir, 'token') } })).toMatchObject({ code: 0, out: web, err: '' });
    expect(zek(['secrets', 'set', 'OTRA'], { env, input: 'x' }).err).toContain('solo tienes permiso de lectura');
    expect(zek(['run', '--env', 'prod', '--', 'true'], { env }).err).toContain('es de «dev»');

    await ana.button('Revocar CI').click();
    await ana.dialog().getByRole('button', { name: /Revocar/ }).click();
    await ana.closed();
    expect(zek(['run', '--', 'true'], { env }).err).toContain('se ha revocado');
  });

  expect(zek(['logout']).code).toBe(0);
  expect(zek(['status'])).toMatchObject({ code: 1 });
  rmSync(dir, { recursive: true });
});
