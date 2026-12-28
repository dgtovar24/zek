import { createHmac } from 'node:crypto';
import { type Browser, type BrowserContext, expect, type Locator, type Page, test as base } from '@playwright/test';

/** Datos de ejemplo. Ninguno debe salir jamás del navegador en claro. */
export const ANA = { username: 'ana', name: 'Ana Ruiz', password: 'caballo pila grapa lunes 93' };
export const BRUNO = { username: 'bruno', name: 'Bruno Sanz', password: 'jirafa lenta come nubes 7' };
export const CARLA = { username: 'carla', name: 'Carla Gil', password: 'tejado azul con ruedas 41' };
export const DORA = { username: 'dora', name: 'Dora Vega', password: 'montaña rusa de papel 58' };
export const ELENA = { username: 'elena', name: 'Elena Mora', password: 'faro verde sin escalera 26' };
export type Account = typeof ANA;

const private_ = new Set([ANA, BRUNO, CARLA, DORA, ELENA].map((a) => a.password));

/** Marca un texto como secreto: la prueba falla si aparece en una petición. */
export function secret<T extends string>(s: T): T {
  private_.add(s);
  return s;
}

const encodings = (s: string) => [s, encodeURIComponent(s), Buffer.from(s).toString('base64').replace(/=+$/, ''), Buffer.from(s).toString('hex')];

/** Vigila lo que sale del navegador y lo que falla en él. */
function watch(context: BrowserContext, problems: string[]) {
  context.on('request', (r) => {
    const sent = [r.url(), r.postData() ?? '', JSON.stringify(r.headers())].join('\n');
    for (const s of private_) {
      if (encodings(s).some((e) => sent.includes(e))) problems.push(`${r.method()} ${r.url()} lleva un secreto en claro`);
    }
    if (!r.url().startsWith('blob:') && new URL(r.url()).origin !== new URL(process.env.ZEK_E2E_URL ?? '').origin && !r.url().startsWith('data:')) {
      problems.push(`petición a otro origen: ${r.url()}`);
    }
  });
  context.on('weberror', (e) => problems.push(`error en la página: ${e.error().message}`));
  context.on('console', (m) => {
    if (m.type() === 'error' && !m.text().startsWith('Failed to load resource')) problems.push(`consola: ${m.text()}`);
  });
}

/** Una persona con su propio navegador. */
export class Person {
  constructor(readonly page: Page, readonly account: Account) {}

  field = (label: string): Locator => this.page.getByLabel(new RegExp(`^${label}\\s*\\*?$`));
  button = (name: string): Locator => this.page.getByRole('button', { name, exact: true });
  link = (name: string): Locator => this.page.getByRole('link', { name, exact: true });
  main = (): Locator => this.page.getByRole('main');
  dialog = (): Locator => this.page.getByRole('dialog');
  heading = (name: string | RegExp): Locator => this.page.getByRole('heading', { name, exact: true });
  secrets = (): Locator => this.page.getByRole('table', { name: 'Secretos' });
  closed = () => expect(this.dialog()).toHaveCount(0);

  async login(password = this.account.password) {
    await this.page.goto('/login');
    await this.field('Usuario').fill(this.account.username);
    await this.field('Contraseña maestra').fill(password);
    await this.button('Iniciar sesión').click();
  }

  async logout() {
    await this.button('Cerrar sesión').first().click();
    await expect(this.heading('Inicia sesión')).toBeVisible();
  }

  async unlock() {
    await this.field('Contraseña maestra').fill(this.account.password);
    await this.button('Desbloquear bóveda').click();
  }

  /** Rellena el alta y devuelve la clave de recuperación. */
  async signUp(): Promise<string> {
    await this.field('Nombre completo').fill(this.account.name);
    const user = this.field('Usuario');
    if (await user.isEditable()) await user.fill(this.account.username);
    await this.field('Contraseña maestra').fill(this.account.password);
    await this.field('Repite la contraseña').fill(this.account.password);
    await this.button('Crear cuenta y generar claves').click();
    const key = secret(await this.page.getByTestId('recovery-key').innerText());
    await this.page.getByRole('checkbox').check();
    await this.button('Entrar en Zek').click();
    return key;
  }

  async createProject(name: string) {
    await this.link('Acme').or(this.link('Proyectos')).first().click();
    await this.main().getByRole('button', { name: 'Nuevo proyecto' }).click();
    await this.field('Nombre del proyecto').fill(name);
    await this.button('Crear proyecto').click();
    await expect(this.heading(/está vacío/)).toBeVisible();
  }

  async importEnv(text: string) {
    await this.main().getByRole('button', { name: 'Importar .env' }).click();
    await this.page.getByLabel(/pega su contenido/).fill(text);
    await this.page.getByRole('button', { name: /Cifrar e importar/ }).click();
    await this.closed();
    await expect(this.secrets()).toBeVisible();
  }

  /** Invita desde el proyecto abierto y devuelve el enlace. */
  async invite(username: string, access: string[]): Promise<string> {
    await this.page.getByRole('link', { name: /Miembros y accesos/ }).click();
    await this.button('Invitar miembro').click();
    await this.field('Nombre de usuario').fill(username);
    for (const a of access) await this.page.getByLabel(a).check();
    await this.button('Crear invitación').click();
    const link = await this.page.getByLabel('Enlace de invitación', { exact: true }).innerText();
    await this.button('Ya lo he entregado').click();
    return link;
  }

  async accept(link: string): Promise<string> {
    await this.page.goto(link);
    await this.link('Crear cuenta para aceptar').click();
    return this.signUp();
  }

  /** Aprueba a la única persona pendiente, con la huella comprobada. */
  async approve() {
    await this.page.reload(); // en uso normal basta con volver a la pestaña
    await this.unlock();
    await this.button('Aprobar y cifrar claves').first().click();
    await this.page.getByRole('checkbox').check();
    await this.dialog().getByRole('button', { name: 'Aprobar y cifrar claves' }).click();
    await this.closed();
  }

  /** Comprueba un valor en la tabla de secretos. */
  async expectValue(key: string, value: string) {
    await this.button(`Ver ${key}`).click();
    await expect(this.secrets().getByRole('row').filter({ has: this.button(`Ocultar ${key}`) })).toContainText(value);
    await this.button(`Ocultar ${key}`).click();
  }
}

export const test = base.extend<{ open: (a: Account) => Promise<Person> }, { problems: string[]; ana: Person }>({
  problems: [async ({}, use) => use([]), { scope: 'worker' }], // eslint-disable-line no-empty-pattern
  open: async ({ browser, problems }, use) => {
    const opened: BrowserContext[] = [];
    await use(async (account) => {
      const p = await newPerson(browser, account, problems);
      opened.push(p.page.context());
      return p;
    });
    for (const c of opened) await c.close();
  },
  ana: [
    async ({ browser, problems }, use) => {
      const ana = await newPerson(browser, ANA, problems);
      await ana.login();
      await expect(ana.heading('Proyectos')).toBeVisible();
      await use(ana);
      await ana.page.context().close();
    },
    { scope: 'worker' },
  ],
});

test.afterEach(({ problems }) => {
  expect(problems.splice(0)).toEqual([]);
});

async function newPerson(browser: Browser, account: Account, problems: string[]) {
  const context = await browser.newContext({ baseURL: process.env.ZEK_E2E_URL, locale: 'es-ES', acceptDownloads: true, permissions: ['clipboard-read', 'clipboard-write'] });
  context.setDefaultTimeout(10_000);
  watch(context, problems);
  return new Person(await context.newPage(), account);
}

/** Código TOTP (RFC 6238) desplazado en ventanas de 30 segundos. */
export function totp(base32: string, shift = 0): string {
  const bits = Array.from(base32.replace(/[\s=]/g, ''), (c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')).join('');
  const key = Buffer.from((bits.match(/.{8}/g) ?? []).map((b) => parseInt(b, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000) + shift));
  const mac = createHmac('sha1', key).update(counter).digest();
  const at = (mac.at(-1) ?? 0) & 15;
  return String((mac.readUInt32BE(at) & 0x7fffffff) % 1_000_000).padStart(6, '0');
}

export { expect };
