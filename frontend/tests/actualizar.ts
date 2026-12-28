import { execFileSync, spawnSync } from 'node:child_process';
import { BRUNO, expect, secret, test } from './zek';

// Empieza en la última versión publicada, con gente, historial y un token.
// A mitad de la prueba el servidor pasa a zek:local, como al actualizar.
const db = secret('postgres://app:de-antes-de-actualizar@db/tienda');
const old = secret('sk_test_primera_version_9921');
const current = secret('sk_test_segunda_version_9922');
const url = process.env.ZEK_E2E_URL ?? '';
const work = process.env.ZEK_E2E_WORK ?? '';
const compose = (...args: string[]) =>
  execFileSync('docker', ['compose', '--project-directory', work, '-p', 'zek-e2e', '-f', `${work}/docker-compose.yml`, '-f', `${work}/docker-compose.e2e.yml`, ...args], { encoding: 'utf8' });

test('actualizar el servidor conserva lo que había', async ({ ana, open }) => {
  test.setTimeout(180_000);
  await ana.createProject('Tienda');
  await ana.importEnv(`DATABASE_URL=${db}\nSTRIPE_KEY=${old}\n`);
  await ana.button('Editar STRIPE_KEY').click();
  await ana.field('Valor').fill(current);
  await ana.button('Guardar y cifrar').click();
  await ana.closed();

  await ana.link('Service Tokens y CLI').click();
  await ana.main().getByRole('button', { name: 'Generar Service Token' }).first().click();
  await ana.field('Nombre').fill('CI');
  await ana.button('Generar token').click();
  const env = { PATH: process.env.PATH ?? '', ZEK_SERVER: url, ZEK_TOKEN: await ana.page.getByTestId('token').innerText() };
  await ana.button('Entendido, cerrar').click();

  const link = await ana.invite(BRUNO.username, ['Lectura en Development']);
  const bruno = await open(BRUNO);
  await bruno.accept(link);
  await expect(bruno.link('Tienda')).toBeVisible();
  await ana.approve();

  compose('up', '--detach', '--no-build', '--wait', 'zek');
  expect(compose('ps', '--format', '{{.Image}}', 'zek').trim()).toBe('zek:local');

  const zek = (...args: string[]) => {
    const r = spawnSync(process.env.ZEK_E2E_CLI ?? 'zek', args, { env, encoding: 'utf8' });
    return { code: r.status, out: r.stdout, err: r.stderr };
  };
  const read = ['run', '-q', '--', 'sh', '-c', 'printf %s "$DATABASE_URL|$STRIPE_KEY"'];

  await test.step('quien ya había entrado sigue dentro y conserva el historial', async () => {
    await ana.page.goto('/');
    await ana.unlock();
    await ana.link('Tienda').click();
    await ana.expectValue('DATABASE_URL', db);
    await ana.button('STRIPE_KEY').click();
    await ana.button('Restaurar v1').click();
    await ana.button('Restaurar esta versión').click();
    await expect(ana.page.getByText('v3', { exact: true })).toBeVisible();
    await ana.button('Cerrar').click();
    await ana.expectValue('STRIPE_KEY', old);
  });

  await test.step('la contraseña y los permisos de antes valen', async () => {
    const again = await open(BRUNO);
    await again.login();
    await again.link('Tienda').click();
    await again.expectValue('DATABASE_URL', db);
  });

  await test.step('el Service Token de antes vale', () => {
    expect(zek(...read)).toMatchObject({ code: 0, out: `${db}|${old}` });
  });

  await test.step('rotar la clave vuelve a cifrar lo de antes, y avisa de los tokens que se pierden', async () => {
    await ana.link('Service Tokens y CLI').click();
    await expect(ana.page.getByRole('row', { name: /^CI/ })).toContainText('Se pierde al rotar');
    await ana.link('Entornos').click();
    await ana.button('Acciones de Development').click();
    await ana.page.getByRole('menuitem', { name: 'Rotar clave' }).click();
    await ana.button('Rotar clave').click();
    await ana.closed();
    await expect(ana.page.getByText('Ya no funcionan estos tokens: CI.')).toBeVisible();
    expect(zek(...read).err).toContain('se ha revocado');
    await ana.link('Secretos').click();
    await ana.expectValue('DATABASE_URL', db);
  });

  expect(compose('run', '--rm', '-T', 'migrate', 'verify-audit-chain')).toMatch(/^ÍNTEGRA/);
});
