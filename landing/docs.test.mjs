import assert from 'node:assert/strict';
import { access, readdir } from 'node:fs/promises';
import { test } from 'node:test';
import { buildDocs, render, sections, slug } from './docs.mjs';

const root = new URL('./', import.meta.url);
const files = new Map(await buildDocs(root, (s) => s));

test('todas las páginas de docs/ están en el índice', async () => {
  const written = (await readdir(new URL('docs/', root))).filter((f) => f.endsWith('.md')).map((f) => f.slice(0, -3));
  assert.deepEqual(sections.flatMap(([, names]) => names).sort(), written.sort());
});

test('ningún enlace interno está roto', async () => {
  for (const [file, html] of files) {
    if (!file.endsWith('.html')) continue;
    const here = `/${file.replace('index.html', '')}`;
    const ids = new Set();
    for (const [, id] of html.matchAll(/\sid="([^"]*)"/g)) {
      assert.ok(!ids.has(id), `${file}: id repetido ${id}`);
      ids.add(id);
    }
    // Los enlaces sin esquema se escriben desde la raíz: /docs/…
    for (const [, link] of html.matchAll(/(?:href|src)="(?!https?:|__SITE__)([^"]*)"/g)) {
      const [path, hash] = link.split('#');
      assert.ok(path === '' || path.startsWith('/'), `${file}: enlace relativo ${link}`);
      const page = path === '' ? here : path;
      if (page.startsWith('/docs/')) {
        const target = files.get(`${page.slice(1)}index.html`);
        assert.ok(target, `${file}: no existe ${link}`);
        if (hash) assert.ok(target.includes(`id="${decodeURIComponent(hash)}"`), `${file}: no existe el apartado ${link}`);
      } else if (page !== '/') await access(new URL(`public${page}`, root));
    }
  }
});

test('el buscador solo lleva a apartados que existen', async () => {
  const { default: index } = await import(`data:text/javascript,${encodeURIComponent(files.get('docs/buscador.js'))}`);
  for (const { url, text } of index) {
    const [path, id] = url.split('#');
    const html = files.get(`${path.slice(1)}index.html`);
    assert.ok(html && (!id || html.includes(`id="${id}"`)), url);
    assert.doesNotMatch(text, /<\/?(?:a|code|div|i|li|p|span|strong|td)\b|&lt;/, url);
  }
});

test('el código se muestra tal cual y los avisos no enseñan su marca', () => {
  const { html } = render('```sh\necho "<b>" # nota\n```\n\n> [!WARNING]\n> Cuidado.\n');
  assert.match(html, /echo &quot;&lt;b&gt;&quot; <i># nota<\/i>/);
  assert.match(html, /class="callout warn"/);
  assert.doesNotMatch(html, /\[!/);
  assert.equal(slug('«Falta aprobar tu clave»'), 'falta-aprobar-tu-clave');
});
