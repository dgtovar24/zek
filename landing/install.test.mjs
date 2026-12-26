// Prueba public/install.sh contra una versión de mentira servida desde este equipo.
import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';
import { access, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { promisify } from 'node:util';

const run = promisify(execFile);
const script = fileURLToPath(new URL('public/install.sh', import.meta.url));
const targets = ['linux_amd64', 'linux_arm64', 'darwin_amd64', 'darwin_arm64'];
const files = new Map();
let dir, server, url;

before(async () => {
  dir = await mkdtemp(join(tmpdir(), 'zek-'));
  await writeFile(join(dir, 'zek'), '#!/bin/sh\necho hola desde zek\n');
  await run('tar', ['-czf', 'zek.tar.gz', 'zek'], { cwd: dir });
  const pack = await readFile(join(dir, 'zek.tar.gz'));
  const sum = createHash('sha256').update(pack).digest('hex');
  for (const t of targets) files.set(`/ok/zek_${t}.tar.gz`, pack).set(`/mal/zek_${t}.tar.gz`, pack);
  files.set('/ok/SHA256SUMS', targets.map((t) => `${sum}  zek_${t}.tar.gz\n`).join(''));
  files.set('/mal/SHA256SUMS', targets.map((t) => `${'0'.repeat(64)}  zek_${t}.tar.gz\n`).join(''));
  server = createServer((req, res) => {
    const body = files.get(req.url);
    res.writeHead(body ? 200 : 404).end(body);
  });
  await new Promise((done) => server.listen(0, '127.0.0.1', done));
  url = `http://127.0.0.1:${server.address().port}`;
});
after(async () => {
  server.close();
  await rm(dir, { recursive: true, force: true });
});

const install = (from, to) =>
  run('sh', [script], { env: { ...process.env, no_proxy: '*', ZEK_DOWNLOAD_URL: url + from, ZEK_INSTALL_DIR: join(dir, to) } });

test('instala el programa y se puede ejecutar', async () => {
  const { stdout } = await install('/ok', 'bien');
  assert.match(stdout, /Instalado en .*\/bien\/zek/);
  assert.equal((await run(join(dir, 'bien/zek'))).stdout, 'hola desde zek\n');
});

test('no instala nada si la suma no coincide', async () => {
  await assert.rejects(install('/mal', 'mal'), /la suma SHA-256 no coincide/);
  await assert.rejects(access(join(dir, 'mal')));
});

test('explica que aún no hay versiones', async () => {
  await assert.rejects(install('/nada', 'nada'), /todavía no haya ninguna versión publicada/);
});
