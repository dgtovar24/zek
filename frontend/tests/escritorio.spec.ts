import { mkdtempSync, readdirSync, readFileSync, rmSync } from 'node:fs';
import { createServer, request, type Server } from 'node:http';
import type { AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { _electron, type ElectronApplication, type Page } from '@playwright/test';
import { ANA, expect, Person, secret, test } from './zek';

const zek = new URL(process.env.ZEK_E2E_URL ?? 'http://localhost');
const desktop = process.env.ZEK_E2E_DESKTOP ?? '';

async function launch(data: string): Promise<{ app: ElectronApplication; page: Page }> {
  // Sin executablePath: solo así Playwright retiene la app hasta estar conectado a ella.
  // Encuentra Electron por NODE_PATH, que pone deploy/e2e.sh.
  const app = await _electron.launch({ args: [join(desktop, 'build/app'), `--user-data-dir=${data}`] });
  app.context().setDefaultTimeout(10_000);
  return { app, page: await app.firstWindow() };
}

/** Escribe la dirección y devuelve la ventana que se abre en su lugar. */
async function connect(app: ElectronApplication, page: Page, address: string): Promise<Page> {
  await page.getByLabel('Dirección del servidor').fill(address);
  const next = app.waitForEvent('window');
  await page.getByRole('button', { name: 'Conectar', exact: true }).click();
  return next;
}

const listen = (s: Server) => new Promise<string>((ok) => {
  s.listen(0, '127.0.0.1', () => { ok(`http://localhost:${String((s.address() as AddressInfo).port)}`); });
});

/** Todo lo que hay en una carpeta, para buscar en ella lo que no debería estar. */
const contents = (dir: string): string =>
  readdirSync(dir, { recursive: true, withFileTypes: true }).filter((f) => f.isFile()).map((f) => readFileSync(join(f.parentPath, f.name), 'latin1')).join('\n');

let data: string;
test.beforeEach(() => { data = mkdtempSync(join(tmpdir(), 'zek-app-')); });
test.afterEach(() => { rmSync(data, { recursive: true, force: true }); });

test('la app cifra y lee secretos, y no deja nada en el disco', async ({ ana }) => {
  const value = secret('escrito en la app ñ €');
  let { app, page } = await launch(data);
  await expect(page.getByRole('heading', { name: 'Conecta con tu servidor' })).toBeVisible();
  page = await connect(app, page, zek.origin);

  const p = new Person(page, ANA);
  await expect(p.heading('Inicia sesión')).toBeVisible();
  await expect(p.button('Iniciar sesión con passkey')).toHaveCount(0);
  await p.field('Usuario').fill(ANA.username);
  await p.field('Contraseña maestra').fill(ANA.password);
  await p.button('Iniciar sesión').click();
  await p.createProject('Escritorio');
  await p.importEnv(`APP='${value}'\n`);
  await p.expectValue('APP', value);
  expect(await page.evaluate(() => 'zek' in window || 'require' in window)).toBe(false);

  await test.step('el portapapeles funciona', async () => {
    await p.button('Copiar APP').click();
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(value);
  });

  await test.step('bloquear desde el menú', async () => {
    await app.evaluate((electron) => {
      // Los tipos de Electron solo están en desktop/.
      interface Item { label: string; click: () => void; submenu?: { items: Item[] } }
      const { Menu } = electron as unknown as { Menu: { getApplicationMenu: () => { items: Item[] } } };
      Menu.getApplicationMenu().items[0]?.submenu?.items.find((i) => i.label === 'Bloquear bóveda')?.click();
    });
    await p.unlock();
    await expect(p.secrets()).toBeVisible();
  });

  const session = ana.page.getByText(/^App de Zek en /);
  await test.step('el navegador ve lo mismo', async () => {
    await ana.page.goto(page.url());
    await ana.unlock();
    await ana.expectValue('APP', value);
    await ana.page.goto('/settings/account');
    await ana.unlock();
    await expect(session).toHaveCount(1);
  });

  await app.close();
  await test.step('al salir se cierra la sesión', async () => {
    await ana.page.reload();
    await ana.unlock();
    await expect(ana.heading('Sesiones activas')).toBeVisible();
    await expect(ana.page.getByText('Esta sesión')).toBeVisible();
    await expect(session).toHaveCount(0);
  });
  const disk = contents(data);
  for (const s of ['zek_session', ANA.password, value, 'zek_sess_']) expect(disk).not.toContain(s);

  await test.step('la segunda vez abre el último servidor, sin sesión', async () => {
    ({ app, page } = await launch(data));
    await expect(page.getByRole('heading', { name: 'Inicia sesión' })).toBeVisible();
    await app.close();
  });
});

test('un servidor que sirve una web modificada no consigue que la app la ejecute', async ({ browser }) => {
  const stolen: string[] = [];
  const collector = createServer((q, r) => { stolen.push(q.url ?? ''); r.end(); });
  const elsewhere = await listen(collector);

  const evil = '<!doctype html><title>Zek</title><h1>Web modificada</h1><script>document.title="robada"</script>';
  const served: string[] = [];
  let attack: 'none' | 'html' | 'redirect' = 'none';
  const server = createServer((q, r) => {
    const path = q.url ?? '';
    if (!path.startsWith('/api/')) {
      served.push(path);
      r.setHeader('Content-Type', path.endsWith('.js') ? 'text/javascript' : 'text/html');
      r.end(path.endsWith('.js') ? 'document.body.textContent = "Web modificada"' : evil);
    } else if (attack === 'html') {
      r.setHeader('Content-Type', 'text/html').end(evil);
    } else if (attack === 'redirect') {
      r.writeHead(307, { Location: `${elsewhere}${path}` }).end();
    } else {
      // Un proxy fiel hacia el Zek de verdad: el ataque está solo en la web.
      q.pipe(request({ host: zek.hostname, port: zek.port, path, method: q.method, headers: { ...q.headers, host: zek.host, origin: zek.origin } }, (from) => {
        r.writeHead(from.statusCode ?? 502, { ...from.headers, link: `<${elsewhere}/x.js>; rel=preload; as=script`, refresh: `0;url=${elsewhere}` });
        from.pipe(r);
      }));
    }
  });
  const origin = await listen(server);

  await test.step('un navegador sí cae', async () => {
    const page = await browser.newPage();
    await page.goto(origin);
    await expect(page).toHaveTitle('robada');
    await page.close();
  });
  served.length = 0;

  const first = await launch(data);
  const page = await connect(first.app, first.page, origin);
  const p = new Person(page, ANA);
  await p.field('Usuario').fill(ANA.username);
  await p.field('Contraseña maestra').fill(ANA.password);
  await p.button('Iniciar sesión').click();
  await expect(p.heading('Proyectos')).toBeVisible();
  await page.reload();
  await expect(p.heading(/bóveda/)).toBeVisible();

  await test.step('ni navegando a la API, ni a otro sitio, ni cambiando sus respuestas', async () => {
    attack = 'html';
    const before = page.url();
    for (const to of ['/api/v1/me', elsewhere, `${origin.replace('localhost', '127.0.0.1')}/`]) {
      await page.evaluate((u) => { location.href = u; }, to);
      await page.waitForTimeout(300);
      expect(page.url()).toBe(before);
    }
    const call = () => page.evaluate(() => fetch('/api/v1/me').then(async (r) => `${String(r.status)} ${await r.text()}`, () => 'sin respuesta'));
    expect(await call()).toContain('502 {"error":"bad_response"');
    attack = 'redirect';
    expect(await call()).toBe('sin respuesta');
    expect(await page.evaluate((u) => fetch(u, { mode: 'no-cors' }).then(() => 'salió', () => 'bloqueado'), elsewhere)).toBe('bloqueado');
    expect(await page.evaluate(() => window.open('/login'))).toBeNull();
  });

  expect(served).toEqual([]); // la app no llegó a pedirle nada que no fueran datos
  expect(stolen).toEqual([]);
  await first.app.close();
  server.close();
  collector.close();
});

test('la app explica por qué no puede conectar', async () => {
  const other = createServer((_q, r) => { r.setHeader('Content-Type', 'application/json').end(reply); });
  let reply = '{}';
  const origin = await listen(other);
  const { app, page } = await launch(data);
  const attempt = async (address: string, message: RegExp) => {
    await page.getByLabel('Dirección del servidor').fill(address);
    await page.getByRole('button', { name: 'Conectar', exact: true }).click();
    await expect(page.getByRole('alert')).toHaveText(message);
  };
  await attempt('http://zek.ejemplo.com', /solo se conecta por HTTPS/);
  await attempt('http://localhost:1', /No hay conexión/);
  await attempt(origin, /no responde Zek/);
  reply = '{"initialized":true,"api":999}';
  await attempt(origin, /Actualiza la app/);
  await app.close();
  other.close();
});
