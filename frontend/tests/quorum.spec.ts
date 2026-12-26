import { CARLA, expect, secret, test } from './zek';

const value = secret('valor-recuperado-por-quorum');

test('dos custodios recuperan la clave de un entorno al que una persona no tenía acceso', async ({ ana, open }) => {
  await ana.createProject('Quórum');
  await ana.importEnv(`LLAVE=${value}\n`);

  await ana.link('Organización').click();
  await ana.button('Invitar a la organización').click();
  await ana.field('Nombre de usuario').fill(CARLA.username);
  await ana.page.getByLabel('Rol en la organización').click();
  await ana.page.getByRole('option', { name: 'Admin de la organización' }).click();
  await ana.button('Crear invitación').click();
  const link = await ana.page.getByLabel('Enlace de invitación', { exact: true }).innerText();
  await ana.button('Ya lo he entregado').click();
  const carla = await open(CARLA);
  await carla.accept(link);

  await ana.page.reload();
  await ana.unlock();
  await ana.button('Activar recuperación').click();
  const people = ana.page.getByRole('combobox', { name: 'Custodios' });
  await people.click();
  await ana.page.getByRole('option', { name: 'Ana Ruiz' }).click();
  await ana.page.getByRole('option', { name: 'Carla Gil' }).click();
  await ana.page.keyboard.press('Escape');
  await ana.button('Repartir fragmentos').click();
  await ana.button('Coincide').click(); // huella de Carla, vista por primera vez
  await expect(ana.page.getByText('2 de 2')).toBeVisible();

  await carla.page.reload();
  await carla.unlock();
  await carla.link('Organización').click();
  await carla.button('Solicitar recuperación').click();
  await carla.field('Motivo').fill('Nadie más tiene acceso');
  await carla.button('Enviar solicitud').click();
  await carla.button('Entregar mi fragmento').click();
  await expect(carla.page.getByText('1 de 2 fragmentos')).toBeVisible();
  await expect(carla.button('Recuperar claves')).toHaveCount(0);

  await ana.page.reload();
  await ana.unlock();
  await ana.button('Entregar mi fragmento').click();
  await expect(ana.page.getByText('2 de 2 fragmentos')).toBeVisible();

  await carla.page.reload();
  await carla.unlock();
  await carla.button('Recuperar claves').click();
  await expect(carla.page.getByText(/Has recuperado/)).toBeVisible();
  await carla.link('Proyectos').click();
  await carla.link('Quórum').click();
  await carla.expectValue('LLAVE', value);
  await ana.link('Proyectos').click();
});
