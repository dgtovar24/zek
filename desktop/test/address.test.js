import assert from 'node:assert/strict';
import { test } from 'node:test';
import { parseAddress } from '../src/address.js';

test('completa y limpia la dirección', () => {
  const cases = /** @type {[string, string, string][]} */ ([
    ['zek.empresa.com', 'https://zek.empresa.com', '/'],
    ['  https://ZEK.empresa.com/login?x=1#y ', 'https://zek.empresa.com', '/'],
    ['localhost', 'https://localhost', '/'],
    ['http://localhost:8080', 'http://localhost:8080', '/'],
    ['10.0.0.4:8443', 'https://10.0.0.4:8443', '/'],
    ['https://z.es/invite/Ab_-9#ABCD-1', 'https://z.es', '/invite/Ab_-9#ABCD-1'],
    ['https://z.es/invite/../api/v1/me', 'https://z.es', '/'],
  ]);
  for (const [text, origin, path] of cases) assert.deepEqual(parseAddress(text), { origin, path }, text);
});

test('rechaza lo que no es una conexión segura', () => {
  for (const text of ['', 'http://zek.empresa.com', 'http://localhost.malo.com', 'file:///etc/passwd', 'javascript://x', 'https://ana:clave@z.es']) {
    assert.throws(() => parseAddress(text), Error, text);
  }
});
