import AxeBuilder from '@axe-core/playwright';
import type { Page } from '@playwright/test';
import { expect, test } from './zek';

async function check(page: Page, where: string) {
  const r = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa']).analyze();
  expect.soft(r.violations.map((v) => `${where}: ${v.id} ${v.nodes.map((n) => n.target.join(' ')).join(' | ')}`)).toEqual([]);
}

test('las pantallas cumplen WCAG 2.2 AA en claro y en oscuro', async ({ ana }) => {
  test.setTimeout(180_000);
  const { page } = ana;
  await ana.createProject('Accesible');
  await ana.importEnv('CLAVE=valor\n');
  for (const colorScheme of ['light', 'dark'] as const) {
    await page.emulateMedia({ colorScheme, reducedMotion: 'reduce' });
    for (const name of ['Secretos', 'Entornos', 'Service Tokens y CLI', 'Auditoría', 'Claves y recuperación', 'Organización']) {
      await ana.link(name).click();
      await expect(ana.link(name)).toHaveAttribute('aria-current', 'page'); // hasta entonces sigue la pantalla anterior
      await expect(page.getByRole('main').getByRole('progressbar')).toHaveCount(0);
      await check(page, `${name} (${colorScheme})`);
      if (name === 'Auditoría') await ana.link('Secretos').click();
      if (name === 'Secretos') {
        await ana.main().getByRole('button', { name: 'Nuevo secreto' }).click();
        await check(page, `Nuevo secreto (${colorScheme})`);
        await ana.button('Cancelar').click();
        await ana.closed();
        for (const [option, title] of [['Mis valores personales', 'Mis valores en Development'], ['Papelera', 'Papelera de Development']] as const) {
          await ana.button('Más opciones').click();
          await page.getByRole('menuitem', { name: option }).click();
          await expect(ana.heading(title)).toBeVisible();
          await check(page, `${title} (${colorScheme})`);
          await ana.button('Cerrar').click();
          await ana.closed();
        }
        await ana.button('CLAVE').click();
        await check(page, `Detalle de un secreto (${colorScheme})`);
        await ana.button('Cerrar').click();
        await ana.button('Más opciones').click();
        await page.getByRole('menuitem', { name: 'Comparar con otro entorno' }).click();
        await expect(ana.heading('Faltan en Staging (1)')).toBeVisible();
        await check(page, `Comparar entornos (${colorScheme})`);
        await ana.link('Volver a los secretos').click();
      }
    }
    await ana.link('Proyectos').click();
    await expect(ana.heading('Proyectos')).toBeVisible();
    await check(page, `Proyectos (${colorScheme})`);
    await ana.link('Accesible').click();
  }
  await page.emulateMedia({ colorScheme: null });
  await ana.link('Acme').click();
});
