// Copia public/ a dist/, genera la documentación (docs.mjs) y rellena dos cosas que dependen de dónde y cuándo se publica:
//
//   __SITE__               la dirección de la página, para el comando de instalación
//   <!--if:x-->…<!--/if--> partes que solo salen si x es «published» (ya hay una
//                          versión que cualquiera puede descargar) o «soon» (aún no)
//
// SITE_URL y PUBLISHED=1|0 fuerzan esos valores.
import { cp, mkdir, readFile, rm, writeFile } from 'node:fs/promises';
import { buildDocs } from './docs.mjs';

const CHECKSUMS = 'https://github.com/dgtovar24/zek/releases/latest/download/SHA256SUMS';

const host = process.env.VERCEL_PROJECT_PRODUCTION_URL;
const site = (process.env.SITE_URL ?? (host ? `https://${host}` : 'http://localhost:4173')).replace(/\/$/, '');

async function hasRelease() {
  if (process.env.PUBLISHED) return process.env.PUBLISHED === '1';
  try {
    return (await fetch(CHECKSUMS, { method: 'HEAD', signal: AbortSignal.timeout(10_000) })).ok;
  } catch {
    return false;
  }
}

const state = (await hasRelease()) ? 'published' : 'soon';
const root = new URL('./', import.meta.url);
const dist = new URL('dist/', root);

await rm(dist, { recursive: true, force: true });
await cp(new URL('public/', root), dist, { recursive: true });

const fill = (text) =>
  text
    .replace(/[ \t]*<!--if:(\w+)-->\n?([\s\S]*?)[ \t]*<!--\/if-->\n?/g, (_, when, body) => (when === state ? body : ''))
    .replaceAll('__SITE__', site);
for (const file of ['index.html', 'install.sh']) {
  const url = new URL(file, dist);
  await writeFile(url, fill(await readFile(url, 'utf8')));
}
for (const [file, text] of await buildDocs(root, fill)) {
  const url = new URL(file, dist);
  await mkdir(new URL('./', url), { recursive: true });
  await writeFile(url, text);
}
console.log(`dist/ listo: ${site}, ${state}`);
