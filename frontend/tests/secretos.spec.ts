import { ANA, expect, secret, test } from './zek';

const db = secret('postgres://app:ejemplo@db:5432/tienda');
const stripe = secret('sk_test_ejemplo_1234567890');
const stripe2 = secret('sk_test_ejemplo_cambiado');

test('importar, editar, restaurar y copiar secretos', async ({ ana }) => {
  await ana.createProject('Tienda');
  await ana.importEnv(`DATABASE_URL="${db}"\nSTRIPE_KEY=${stripe}\n`);
  await ana.expectValue('DATABASE_URL', db);

  await ana.button('Editar STRIPE_KEY').click();
  await ana.field('Valor').fill(stripe2);
  await ana.button('Guardar y cifrar').click();
  await ana.closed();
  await ana.expectValue('STRIPE_KEY', stripe2);

  await ana.button('STRIPE_KEY').click();
  await ana.button('Restaurar v1').click();
  await ana.button('Restaurar esta versión').click();
  await expect(ana.page.getByText('v3', { exact: true })).toBeVisible();
  await ana.button('Cerrar').click();
  await ana.expectValue('STRIPE_KEY', stripe);

  await ana.button('Copiar STRIPE_KEY').click();
  expect(await ana.page.evaluate(() => navigator.clipboard.readText())).toBe(stripe);

  // Al entorno protegido solo se escribe escribiendo su nombre.
  await ana.page.getByLabel('Elegir DATABASE_URL').check();
  await ana.button('Copiar a otro entorno').click();
  await ana.page.getByLabel('Entorno de destino').click();
  await ana.page.getByRole('option', { name: /Production/ }).click();
  await expect(ana.button('Cifrar y copiar')).toBeDisabled();
  await ana.page.getByLabel('Escribe prod para confirmar').fill('prod');
  await ana.button('Cifrar y copiar').click();
  await ana.closed();
});

test('recargar o bloquear borra las claves, y nada queda en el navegador', async ({ open }) => {
  const ana = await open(ANA);
  await ana.login();
  await ana.link('Tienda').click();
  await ana.expectValue('DATABASE_URL', db);
  const url = ana.page.url();
  const stored = await ana.page.evaluate(async () => [localStorage.length, sessionStorage.length, (await indexedDB.databases()).length, document.cookie]);
  expect(stored).toEqual([0, 0, 0, '']);

  await ana.page.reload();
  await expect(ana.heading('Desbloquea tu bóveda')).toBeVisible();
  await ana.field('Contraseña maestra').fill('no es esta contraseña');
  await ana.button('Desbloquear bóveda').click();
  await expect(ana.page.getByRole('alert')).toBeVisible();
  await ana.unlock();
  await expect(ana.page).toHaveURL(url); // vuelve a donde estaba
  await expect(ana.secrets()).toBeVisible();

  await ana.page.getByRole('button', { name: 'Bloquear bóveda ahora' }).click();
  await expect(ana.heading('Desbloquea tu bóveda')).toBeVisible();
});

test('la bóveda se bloquea sola tras 15 minutos sin actividad', async ({ open }) => {
  const ana = await open(ANA);
  await ana.page.clock.install();
  await ana.login();
  await ana.link('Tienda').click();
  await expect(ana.secrets()).toBeVisible();
  await ana.page.clock.runFor('14:00');
  await expect(ana.secrets()).toBeVisible();
  await ana.page.clock.runFor('01:10');
  await expect(ana.heading('Desbloquea tu bóveda')).toBeVisible();
  await expect(ana.page.getByText('Se bloqueó sola tras 15 minutos')).toBeVisible();
});
