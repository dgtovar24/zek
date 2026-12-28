import { spawnSync } from 'node:child_process';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { ANA, ELENA, expect, secret, test } from './zek';

const pass = secret('clave-larga-de-la-base-77');
const mine = secret('clave-solo-de-ana-en-su-equipo');
const next = secret('clave-nueva-tras-la-propuesta');
const url = process.env.ZEK_E2E_URL ?? '';

test('referencias, valores personales, renovación, papelera y comparación', async ({ ana }) => {
  const { page } = ana;
  await ana.createProject('Mejoras');
  await ana.importEnv(`DB_PASS=${pass}\nDB_URL='postgres://app:\${{DB_PASS}}@db'\nROTA='\${{NO_EXISTE}}'\nVIEJA=valor-antiguo\n`);

  await test.step('referencias', async () => {
    await expect(ana.secrets().getByRole('row', { name: /ROTA/ })).toContainText('Referencia rota');
    await ana.button('Copiar DB_URL').click();
    await expect(page.getByText(/DB_URL copiado/)).toBeVisible();
    expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(`postgres://app:${pass}@db`);
    await ana.button('Copiar ROTA').click();
    await expect(page.getByText(/«NO_EXISTE», que no existe/)).toBeVisible();
  });

  await test.step('fecha de renovación', async () => {
    await ana.button('Editar DB_PASS').click();
    await ana.field('Renovar antes del \\(opcional\\)').fill('2020-01-31');
    await ana.button('Guardar y cifrar').click();
    await ana.closed();
    await expect(ana.secrets().getByRole('row', { name: /DB_PASS/ })).toContainText('Renovación vencida');
    await page.getByRole('button', { name: /^Avisos/ }).click();
    await expect(page.getByRole('menuitem', { name: /1 secreto por renovar/ })).toBeVisible();
    await page.keyboard.press('Escape');
  });

  await test.step('valor personal', async () => {
    await ana.button('DB_PASS').click();
    await ana.button('Poner un valor mío').click();
    await ana.field('Valor').fill(mine);
    await ana.button('Guardar solo para mí').click();
    await expect(ana.button('Quitar tu valor')).toBeVisible();
    await ana.button('Cerrar').click();
    await expect(ana.secrets().getByRole('row', { name: /DB_PASS/ })).toContainText('Tienes tu valor');
    await ana.expectValue('DB_PASS', pass); // el del equipo no cambia
  });

  await test.step('papelera', async () => {
    await ana.button('Eliminar VIEJA').click();
    await ana.button('Eliminar').click();
    await ana.closed();
    await expect(ana.button('VIEJA')).toHaveCount(0);
    await ana.button('Más opciones').click();
    await page.getByRole('menuitem', { name: 'Papelera' }).click();
    await ana.button('Restaurar VIEJA').click();
    await ana.button('Restaurar').click();
    await expect(page.getByText('Está vacía.')).toBeVisible();
    await ana.button('Cerrar').click();
    await ana.expectValue('VIEJA', 'valor-antiguo');
  });

  await test.step('comparar y copiar lo que falta', async () => {
    await ana.button('Más opciones').click();
    await page.getByRole('menuitem', { name: 'Comparar con otro entorno' }).click();
    const missing = page.getByRole('region', { name: 'Faltan en Staging' });
    await expect(missing).toContainText('DB_URL');
    await missing.getByRole('button', { name: 'Copiar a Staging' }).click();
    await ana.button('Cifrar y copiar').click();
    await expect(ana.heading('No hay diferencias')).toBeVisible();
    await ana.link('Volver a los secretos').click();
  });
});

test('la CLI usa lo mismo, y un token sobrevive a la rotación', async ({ ana }) => {
  const dir = mkdtempSync(join(tmpdir(), 'zek-e2e-'));
  const sh = (command: string, args: string[], { env = {}, input = '' }: { env?: Record<string, string>; input?: string } = {}) => {
    const r = spawnSync(command, args, { cwd: dir, input, encoding: 'utf8', env: { PATH: process.env.PATH ?? '', XDG_CONFIG_HOME: join(dir, 'config'), ZEK_KEYRING: 'file', ...env } });
    return { code: r.status, out: r.stdout, err: r.stderr };
  };
  const zek = (args: string[], options = {}) => sh(process.env.ZEK_E2E_CLI ?? 'zek', args, options);
  expect(zek(['login', url, '-u', 'ana', '--password-stdin'], { input: ANA.password })).toMatchObject({ code: 0 });
  expect(zek(['init', '--project', 'mejoras'])).toMatchObject({ code: 0 });

  // Una referencia rota se dice; no se entrega a medias.
  expect(zek(['run', '--', 'true']).err).toContain('NO_EXISTE');
  expect(zek(['secrets', 'delete', 'ROTA', '--yes'])).toMatchObject({ code: 0 });

  const show = ['sh', '-c', 'printf %s "$DB_URL"'];
  const run = zek(['run', '--', ...show]);
  expect(run).toMatchObject({ code: 0, out: `postgres://app:${mine}@db` });
  expect(run.err).toContain('1 personal: DB_PASS');
  expect(run.err).toContain('1 secreto por renovar');
  expect(zek(['run', '--no-personal', '--', ...show]).out).toBe(`postgres://app:${pass}@db`);
  expect(zek(['secrets', 'get', 'DB_URL', '--raw']).out).toBe('postgres://app:${{DB_PASS}}@db');
  expect(zek(['secrets', 'set', 'SOLO_MIA', '--personal'], { input: 'x' })).toMatchObject({ code: 0 });
  expect(zek(['secrets', 'list']).out).toMatch(/SOLO_MIA.*solo tuyo/);

  // Subir lo que se bajó no cambia nada, aunque traiga las referencias resueltas.
  writeFileSync(join(dir, 'x.env'), zek(['pull']).out);
  expect(zek(['push', 'x.env', '--yes']).err).toContain('ya está al día');

  expect(zek(['secrets', 'trash']).out).toContain('ROTA');
  expect(zek(['secrets', 'restore', 'ROTA'])).toMatchObject({ code: 0 });
  expect(zek(['secrets', 'delete', 'ROTA', '--yes'])).toMatchObject({ code: 0 });

  const diff = zek(['diff', 'dev', 'staging', '--exit-code']);
  expect(diff.code).toBe(1);
  expect(diff.out).toContain('Solo en staging:\n  - ROTA');
  expect(diff.out).not.toContain(pass);
  expect(zek(['secrets', 'delete', 'ROTA', '--yes', '--env', 'staging'])).toMatchObject({ code: 0 });

  // El hook impide confirmar un secreto, y dice dónde está sin enseñarlo.
  const git = (...args: string[]) => sh('git', ['-c', 'user.name=x', '-c', 'user.email=x@x.test', ...args], { env: { PATH: `${join(process.env.ZEK_E2E_CLI ?? '/', '..')}:${process.env.PATH ?? ''}` } });
  git('init', '-q');
  writeFileSync(join(dir, '.gitignore'), 'config\nx.env\n');
  expect(zek(['scan', '--install-hook'])).toMatchObject({ code: 0 });
  writeFileSync(join(dir, 'app.js'), `// hola\nconst p = '${pass}';\n`);
  git('add', '.');
  const blocked = git('commit', '-m', 'x');
  expect(blocked.code).toBe(1);
  expect(blocked.out + blocked.err).toContain('app.js:2  DB_PASS (dev)');
  expect(blocked.out + blocked.err).not.toContain(pass);
  writeFileSync(join(dir, 'app.js'), 'const p = process.env.DB_PASS;\n');
  git('add', '.');
  expect(git('commit', '-m', 'x')).toMatchObject({ code: 0 });

  await test.step('rotar no rompe los Service Tokens', async () => {
    await ana.link('Service Tokens y CLI').click();
    await ana.main().getByRole('button', { name: 'Generar Service Token' }).first().click();
    await ana.field('Nombre').fill('Despliegue');
    await ana.button('Generar token').click();
    const env = { ZEK_SERVER: url, ZEK_TOKEN: await ana.page.getByTestId('token').innerText() };
    await ana.button('Entendido, cerrar').click();
    for (let i = 0; i < 2; i++) {
      await ana.link('Entornos').click();
      await ana.button('Acciones de Development').click();
      await ana.page.getByRole('menuitem', { name: 'Rotar clave' }).click();
      await ana.button('Rotar clave').click();
      await ana.closed();
    }
    expect(zek(['run', '-q', '--', ...show], { env })).toMatchObject({ code: 0, out: `postgres://app:${pass}@db` });
    expect(zek(['run', '-q', '--', ...show]).out).toBe(`postgres://app:${mine}@db`); // los personales tampoco se pierden

    await ana.button('Acciones de Development').click();
    await ana.page.getByRole('menuitem', { name: 'Rotar clave' }).click();
    await ana.page.getByLabel('Revocar también sus Service Tokens').check();
    await ana.button('Rotar clave').click();
    await ana.closed();
    expect(zek(['run', '--', 'true'], { env }).err).toContain('se ha revocado');
  });
  expect(zek(['logout']).code).toBe(0);
  rmSync(dir, { recursive: true });
});

test('un cambio en producción necesita a otra persona', async ({ ana, open }) => {
  const { page } = ana;
  await ana.link('Entornos').click();
  const production = page.getByRole('listitem').filter({ has: ana.heading('Production') });
  const approval = production.getByRole('switch', { name: 'Otra persona debe aprobar los cambios' });
  await approval.click();
  await ana.page.getByLabel('Escribe prod para confirmar').fill('prod');
  await ana.button('Exigir aprobación').click();
  await expect(ana.dialog().getByRole('alert').last()).toContainText('dos'); // aún está sola
  await ana.button('Cancelar').click();

  const link = await ana.invite(ELENA.username, ['Escritura en Production']);
  const elena = await open(ELENA);
  await elena.accept(link);
  await ana.approve();
  await ana.link('Entornos').click();
  await approval.click();
  await ana.page.getByLabel('Escribe prod para confirmar').fill('prod');
  await ana.button('Exigir aprobación').click();
  await ana.closed();
  await expect(approval).toBeChecked();

  await production.getByRole('link', { name: 'Ir a secretos' }).click();
  await ana.main().getByRole('button', { name: 'Nuevo secreto' }).click();
  await ana.field('Clave').fill('DB_PASS');
  await ana.field('Valor').fill(next);
  await page.getByLabel(/Motivo del cambio/).fill('Cambio de proveedor');
  await ana.button('Guardar y cifrar').click();
  await expect(page.getByText(/Propuesta enviada con 1 cambio/)).toBeVisible();
  await expect(ana.heading('Production está vacío')).toBeVisible();
  await ana.link('Revisar').click();
  await expect(page.getByText('La tiene que aprobar otra persona.')).toBeVisible();
  await expect(ana.button('Aprobar y aplicar')).toHaveCount(0);

  await elena.page.reload();
  await elena.unlock();
  await elena.link('Mejoras').click();
  await elena.link('Revisar').click();
  await expect(elena.page.getByText('Cambio de proveedor')).toBeVisible();
  await elena.button('Ver DB_PASS').click();
  await expect(elena.page.getByText(next)).toBeVisible();
  await elena.button('Aprobar y aplicar').click();
  await elena.page.getByLabel('Escribe prod para confirmar').fill('prod');
  await elena.dialog().getByRole('button', { name: 'Aprobar y aplicar' }).click();
  await expect(elena.heading('No hay nada que revisar')).toBeVisible();
  await elena.link('Secretos').click();
  await elena.expectValue('DB_PASS', next);
});
