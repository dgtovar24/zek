import { ANA, expect, test } from './zek';

test('el primer administrador crea la organización', async ({ open }) => {
  const ana = await open(ANA);
  await ana.page.goto('/');
  await expect(ana.page).toHaveURL(/\/setup$/);
  await ana.field('Token de arranque').fill(process.env.ZEK_E2E_TOKEN ?? '');
  await ana.field('Organización').fill('Acme');
  await ana.signUp();
  await expect(ana.heading('Proyectos')).toBeVisible();

  const otra = await open(ANA);
  await otra.page.goto('/setup');
  await expect(otra.page).toHaveURL(/\/login$/); // ya no se puede repetir
});
