import assert from 'node:assert/strict';
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, test } from 'node:test';
import { probe, respond } from '../src/responses.js';

const root = mkdtempSync(join(tmpdir(), 'zek-web-'));
after(() => rmSync(root, { recursive: true }));
const web = join(root, 'web');
mkdirSync(join(web, 'assets'), { recursive: true });
writeFileSync(join(web, 'index.html'), '<meta content="__ZEK_CSP_NONCE__">');
writeFileSync(join(web, 'assets/a.js'), 'propio');
writeFileSync(join(root, 'fuera.js'), 'fuera');

const origin = 'https://z.es';
/** @type {{ url: string, init: any }[]} */
const sent = [];
/** @param {() => Response} reply */
const server = (reply) => ({
  origin,
  web,
  send: /** @type {typeof fetch} */ (async (url, init) => {
    sent.push({ url: String(url), init });
    return reply();
  }),
});
const silent = server(() => assert.fail('no debía llegar al servidor'));

test('el código sale de la app y nunca del servidor', async () => {
  const js = await respond(silent, new Request(`${origin}/assets/a.js`));
  assert.equal(await js.text(), 'propio');
  for (const path of ['/', '/login', '/projects/1/secrets', '/invite/a.b']) {
    const r = await respond(silent, new Request(origin + path));
    const nonce = /content="([^"]+)"/.exec(await r.text())?.[1];
    assert.ok(nonce && r.headers.get('Content-Security-Policy')?.includes(`'nonce-${nonce}'`), path);
  }
  for (const path of ['/otro.js', '/assets/no.js', '/..%2ffuera.js', '/%2e%2e%2ffuera.js']) {
    const r = await respond(silent, new Request(origin + path));
    assert.equal(r.status, 404, path);
  }
  assert.equal((await respond(silent, new Request('https://otro.es/api/v1/me'))).status, 403);
  assert.equal((await respond(silent, new Request(`${origin}/login`, { method: 'POST', body: 'x' }))).status, 405);
});

test('a la API solo viajan las cabeceras necesarias y solo vuelven datos', async () => {
  const s = server(() => new Response('{"a":1}', { headers: { 'Content-Type': 'application/json', Link: '<https://malo>', Refresh: '0', 'Set-Cookie': 'a=1' } }));
  const r = await respond(s, new Request(`${origin}/api/v1/x`, { method: 'POST', body: '{}', headers: { Accept: '*/*', 'Content-Type': 'application/json', 'X-CSRF-Token': 't', 'X-Otra': 'no' } }));
  assert.deepEqual(await r.json(), { a: 1 });
  for (const h of ['Link', 'Refresh', 'Set-Cookie']) assert.equal(r.headers.get(h), null, h);
  assert.deepEqual(sent.at(-1)?.init.headers, { Origin: origin, Accept: '*/*', 'Content-Type': 'application/json', 'X-CSRF-Token': 't' });
  assert.equal(sent.at(-1)?.init.redirect, 'error');

  for (const type of ['text/html', 'text/javascript', 'application/jsonx', '']) {
    const bad = await respond(server(() => new Response('<script>', { headers: { 'Content-Type': type } })), new Request(`${origin}/api/v1/x`));
    assert.equal(bad.status, 502, type);
    assert.equal((await bad.json()).error, 'bad_response');
  }
  assert.equal((await respond(server(() => new Response(null, { status: 204 })), new Request(`${origin}/api/v1/x`))).status, 204);
});

test('distingue un Zek compatible de lo demás', async () => {
  /** @param {unknown} body */
  const ask = (body) => probe(origin, 2, async () => new Response(JSON.stringify(body)));
  assert.equal(await ask({ initialized: true, api: 2 }), null);
  assert.match((await ask({ initialized: true, api: 3 })) ?? '', /Actualiza la app/);
  assert.match((await ask({ initialized: true })) ?? '', /actualizar el servidor/);
  assert.match((await ask({ hola: 1 })) ?? '', /no responde Zek/);
  assert.match((await probe(origin, 2, async () => { throw new Error('net::ERR_CERT_AUTHORITY_INVALID'); })) ?? '', /certificado/);
});
