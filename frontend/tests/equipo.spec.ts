import { BRUNO, expect, secret, test } from './zek';

const value = secret('valor-del-equipo-5521');
secret('CLAVE_DEL_EQUIPO'); // los nombres tampoco salen en claro

test('invitar, aprobar con huella, leer y revocar rotando la clave', async ({ ana, open }) => {
  await ana.createProject('Equipo');
  await ana.importEnv(`CLAVE_DEL_EQUIPO=${value}\n`);
  const link = await ana.invite(BRUNO.username, ['Lectura en Development']);

  const bruno = await open(BRUNO);
  await bruno.accept(link);
  await bruno.link('Equipo').click();
  await expect(bruno.heading(/Falta aprobar/)).toBeVisible(); // sin aprobar no hay clave
  await ana.approve();
  await bruno.button('Comprobar estado de nuevo').click();
  await bruno.expectValue('CLAVE_DEL_EQUIPO', value);
  await expect(bruno.button('Editar CLAVE_DEL_EQUIPO')).toHaveCount(0); // solo lectura

  // La invitación no sirve dos veces.
  const otro = await open(BRUNO);
  await otro.page.goto(link);
  await expect(otro.page.getByText(/no es válida|ya se usó|caducado/)).toBeVisible();

  await ana.button('Acciones de Bruno Sanz').click();
  await ana.page.getByRole('menuitem', { name: 'Revocar acceso' }).click();
  await ana.button('Revocar y rotar claves').click();
  await expect(ana.heading('Secretos que conviene cambiar')).toBeVisible();
  await expect(ana.dialog()).toContainText('CLAVE_DEL_EQUIPO');
  await ana.button('Entendido').click();
  await ana.link('Secretos').click();
  await ana.expectValue('CLAVE_DEL_EQUIPO', value); // cifrado de nuevo con la clave v2

  await bruno.page.reload();
  await bruno.unlock();
  await expect(bruno.secrets()).toHaveCount(0);

  await ana.link('Auditoría').click();
  await expect(ana.page.getByRole('table', { name: 'Eventos' })).toContainText('Clave rotada');
});
