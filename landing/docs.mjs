// Convierte docs/*.md en las páginas de /docs/ y en el índice de su buscador.
// Para añadir una página: crea el archivo y ponlo en «sections».
import { readFile } from 'node:fs/promises';
import { Marked } from 'marked';

export const sections = [
  ['Empezar', ['index', 'inicio-rapido', 'conceptos']],
  ['La web y la app', ['secretos', 'proyectos', 'equipo', 'cuenta', 'organizacion', 'escritorio']],
  ['Terminal, CI/CD y agentes', ['cli', 'cli-referencia', 'ci-cd', 'kubernetes', 'mcp']],
  ['Tu servidor', ['servidor', 'operacion', 'verificar', 'problemas']],
  ['Seguridad y API', ['seguridad', 'criptografia', 'api']],
];

const urlOf = (name) => (name === 'index' ? '/docs/' : `/docs/${name}/`);
const escape = (s) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]);
const icon = (name, cls = '') => `<svg${cls && ` class="${cls}"`} aria-hidden="true"><use href="#i-${name}"/></svg>`;

/** El mismo identificador que GitHub: minúsculas, sin signos y con guiones. */
export const slug = (s) => s.toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, '').trim().replace(/\s/g, '-');

const entities = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&#39;': "'" };
const inline = /^<\/?(?:a|code|em|i|span|strong)\b/;

/** El texto de un HTML nuestro. Es para buscar y nombrar apartados: no vale para limpiar HTML ajeno. */
const plain = (html) => html
  .split(/(<[^>]+>|&(?:amp|lt|gt|quot|#39);)/)
  // Al partir con un grupo, las posiciones impares son las etiquetas y entidades.
  .map((part, i) => (i % 2 === 0 ? part : entities[part] ?? (inline.test(part) ? '' : ' ')))
  .join('').replace(/\s+/g, ' ').trim();

/** Atenúa los comentarios de las órdenes de terminal. */
const comments = (code) => escape(code).replace(/(^|\s)(# .*)$/gm, '$1<i>$2</i>');

/** Devuelve el HTML de un documento y sus apartados: { id, title, depth, text }. */
export function render(markdown) {
  const parts = [{ id: '', title: '', depth: 1, text: '' }];
  const seen = new Map();
  const md = new Marked({
    renderer: {
      heading({ tokens, depth }) {
        const html = this.parser.parseInline(tokens);
        const title = plain(html);
        const n = seen.get(slug(title)) ?? 0;
        seen.set(slug(title), n + 1);
        const id = slug(title) + (n ? `-${n}` : '');
        parts.push({ id, title, depth, text: '' });
        return `<h${depth} id="${id}"><a href="#${id}">${html}</a></h${depth}>\n`;
      },
      code({ text, lang }) {
        const html = ['sh', 'yaml', 'dockerfile'].includes(lang) ? comments(text) : escape(text);
        // Lo que no se copia (esquemas, formas de una orden) va sin botón.
        const copy = lang === 'text' ? '' : `<button type="button" class="tool" data-copy aria-label="Copiar" hidden>${icon('copy', 'off')}${icon('check', 'on')}</button>`;
        return `<div class="code"><pre tabindex="0"><code>${html}</code></pre>${copy}</div>\n`;
      },
      table(token) {
        const row = (cells, tag) => `<tr>${cells.map((c, i) => `<${tag}${tag === 'th' ? ' scope="col"' : ''}>${this.parser.parseInline(c.tokens) || (i ? '' : '<span class="visually-hidden">Permiso</span>')}</${tag}>`).join('')}</tr>`;
        return `<div class="table" tabindex="0" role="region" aria-label="Tabla"><table><thead>${row(token.header, 'th')}</thead><tbody>${token.rows.map((r) => row(r, 'td')).join('')}</tbody></table></div>\n`;
      },
      blockquote({ tokens }) {
        const html = this.parser.parse(tokens);
        const kind = /^<p>\[!(NOTE|WARNING)\]\s*/.exec(html);
        if (!kind) return `<blockquote>${html}</blockquote>\n`;
        const warn = kind[1] === 'WARNING';
        return `<div class="callout${warn ? ' warn' : ''}">${icon(warn ? 'warning' : 'info')}<div><p><span class="visually-hidden">${warn ? 'Atención' : 'Nota'}: </span>${html.slice(kind[0].length)}</div></div>\n`;
      },
      image({ href, text }) {
        return `<img src="${href}" alt="${escape(text)}" width="1366" height="860" loading="lazy">`;
      },
    },
  });
  const html = md.parse(markdown);
  // El texto de cada apartado va de su título al siguiente.
  html.split(/<h[23] id="[^"]*">.*?<\/h[23]>/s).forEach((chunk, i) => { parts[i].text = plain(chunk); });
  return { html, parts };
}

function nav(pages, current) {
  return sections.map(([title, names]) => `<h2>${title}</h2><ul>${names.map((n) => `<li><a href="${urlOf(n)}"${n === current ? ' aria-current="page"' : ''}>${escape(pages.get(n).title)}</a></li>`).join('')}</ul>`).join('');
}

const step = (pages, name, cls, label) => (name ? `<a class="${cls}" href="${urlOf(name)}"><span>${label}</span>${escape(pages.get(name).title)}</a>` : '<span></span>');

/** Genera todas las páginas. «fill» rellena __SITE__ y las partes condicionales. */
export async function buildDocs(root, fill) {
  const template = fill(await readFile(new URL('docs/_plantilla.html', root), 'utf8'));
  const order = sections.flatMap(([, names]) => names);
  const pages = new Map();
  for (const name of order) {
    const source = fill(await readFile(new URL(`docs/${name}.md`, root), 'utf8'));
    const [, title, description, body] = /^---\ntitle: (.+)\ndescription: (.+)\n---\n([\s\S]*)$/.exec(source) ?? [];
    if (!title) throw new Error(`docs/${name}.md no empieza por title y description`);
    pages.set(name, { title, description, ...render(body) });
  }
  const files = order.map((name, i) => {
    const page = pages.get(name);
    const toc = page.parts.filter((p) => p.depth === 2);
    const values = {
      title: escape(page.title),
      description: escape(page.description),
      url: urlOf(name),
      nav: nav(pages, name),
      body: page.html,
      toc: toc.length > 1 ? `<h2>En esta página</h2><ul>${toc.map((p) => `<li><a href="#${p.id}">${escape(p.title)}</a></li>`).join('')}</ul>` : '',
      steps: step(pages, order[i - 1], 'prev', 'Anterior') + step(pages, order[i + 1], 'next', 'Siguiente'),
    };
    return [`docs/${name === 'index' ? '' : `${name}/`}index.html`, template.replace(/\{\{(\w+)\}\}/g, (_, k) => values[k])];
  });
  const index = order.flatMap((name) => {
    const { title, description, parts } = pages.get(name);
    return parts.map((p) => ({ page: title, title: p.title, url: urlOf(name) + (p.id && `#${p.id}`), text: p.id ? p.text : `${description} ${p.text}` }));
  });
  files.push(['docs/buscador.js', `export default ${JSON.stringify(index)};\n`]);
  return files;
}
