/**
 * Qué recibe la página en cada petición. Es la pieza que sostiene la promesa
 * de la app: el código sale siempre de aquí dentro, y del servidor solo se
 * aceptan datos. Este módulo no depende de Electron.
 */
import { randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { extname, join, sep } from 'node:path';

const types = /** @type {Record<string, string>} */ ({
  '.css': 'text/css; charset=utf-8',
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.wasm': 'application/wasm',
  '.woff2': 'font/woff2',
});

const common = {
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'no-referrer',
  'Cross-Origin-Opener-Policy': 'same-origin',
  'Cross-Origin-Embedder-Policy': 'require-corp',
  'Cross-Origin-Resource-Policy': 'same-origin',
  'Cache-Control': 'no-store',
};

/** La misma política que pone el servidor (backend/internal/http/spa.go). */
const documentCsp = (/** @type {string} */ nonce) =>
  `default-src 'none'; script-src 'self'; style-src 'self' 'nonce-${nonce}'; img-src 'self' data:; font-src 'self'; ` +
  `connect-src 'self'; worker-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'; object-src 'none'`;
const assetCsp = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; frame-ancestors 'none'";

/**
 * Lee un archivo de una carpeta de la app, sin salir de ella.
 * @param {string} root
 * @param {string} pathname
 */
async function read(root, pathname) {
  const file = join(root, decodeURIComponent(pathname));
  if (!file.startsWith(root + sep) || !types[extname(file)]) return null;
  try {
    return { body: await readFile(file), type: /** @type {string} */ (types[extname(file)]) };
  } catch {
    return null;
  }
}

/**
 * Un archivo de la interfaz, o index.html si es una ruta de la aplicación.
 * @param {string} root
 * @param {string} pathname
 */
export async function fromApp(root, pathname) {
  const file = pathname === '/index.html' ? null : await read(root, pathname);
  if (file) return new Response(new Uint8Array(file.body), { headers: { ...common, 'Content-Type': file.type, 'Content-Security-Policy': assetCsp } });
  if (extname(pathname) && !pathname.startsWith('/invite/')) return new Response(null, { status: 404, headers: common });
  const nonce = randomBytes(24).toString('base64');
  const html = (await readFile(join(root, 'index.html'), 'utf8')).replaceAll('__ZEK_CSP_NONCE__', nonce);
  return new Response(html, { headers: { ...common, 'Content-Type': 'text/html; charset=utf-8', 'Content-Security-Policy': documentCsp(nonce) } });
}

/** @param {number} status @param {string} error @param {string} message */
const failure = (status, error, message) =>
  new Response(JSON.stringify({ error, message }), { status, headers: { ...common, 'Content-Type': 'application/json; charset=utf-8' } });

/**
 * Pide algo a la API y devuelve solo datos. Las cabeceras de la respuesta se
 * descartan salvo dos, y lo que no sea JSON o CSV no llega a la página.
 * @param {Request} request
 * @param {typeof fetch} send
 */
export async function fromServer(request, send) {
  /** @type {Record<string, string>} */
  const headers = { Origin: new URL(request.url).origin }; // Zek rechaza lo que no venga de su propio origen
  for (const name of ['Accept', 'Content-Type', 'X-CSRF-Token']) {
    const v = request.headers.get(name);
    if (v) headers[name] = v;
  }
  const res = await send(request.url, {
    method: request.method,
    headers,
    ...(request.body && { body: await request.arrayBuffer() }),
    credentials: 'include',
    cache: 'no-store',
    redirect: 'error',
  });
  if (res.status === 204) return new Response(null, { status: 204, headers: common });
  const type = res.headers.get('Content-Type') ?? '';
  if (!/^(application\/json|text\/csv)(;|$)/i.test(type)) {
    await res.body?.cancel();
    return failure(502, 'bad_response', 'El servidor respondió algo que no son datos de Zek. La app lo ha descartado.');
  }
  const name = res.headers.get('Content-Disposition');
  return new Response(res.body, {
    status: res.status,
    headers: { ...common, 'Content-Type': type, 'Content-Security-Policy': "default-src 'none'; sandbox", ...(name && { 'Content-Disposition': name }) },
  });
}

/**
 * Atiende una petición de la página de un servidor.
 * @param {{ origin: string, web: string, send: typeof fetch }} server
 * @param {Request} request
 */
export async function respond({ origin, web, send }, request) {
  const url = new URL(request.url);
  if (url.origin !== origin) return failure(403, 'blocked', 'Zek solo habla con tu servidor.');
  if (url.pathname === '/api' || url.pathname.startsWith('/api/')) return fromServer(request, send);
  if (request.method !== 'GET' && request.method !== 'HEAD') return new Response(null, { status: 405, headers: common });
  return fromApp(web, url.pathname);
}

/**
 * Comprueba que al otro lado hay un Zek con el que esta versión se entiende.
 * @param {string} origin
 * @param {number} api versión de la API que conoce esta app
 * @param {typeof fetch} send
 */
export async function probe(origin, api, send) {
  /** @type {any} */
  let status;
  try {
    const res = await send(`${origin}/api/v1/status`, { headers: { Origin: origin }, cache: 'no-store', redirect: 'error', credentials: 'omit', signal: AbortSignal.timeout(15_000) });
    if (res.status === 429) return 'Demasiados intentos. Espera un minuto y vuelve a probar.';
    status = res.ok ? await res.json() : null;
  } catch (e) {
    const text = String(e);
    if (text.includes('ERR_CERT_')) {
      return 'Este equipo no confía en el certificado del servidor. Si usa su propia autoridad, instala su certificado raíz en el sistema: lo explica docs/operacion.md.';
    }
    if (/ERR_SSL_|ERR_BAD_SSL/.test(text)) return 'No se pudo abrir una conexión segura. El servidor debe admitir TLS 1.3.';
    if (e instanceof SyntaxError || text.includes('ERR_UNEXPECTED_REDIRECT') || text.includes('redirect')) return 'En esa dirección no responde Zek.';
    return 'No hay conexión con el servidor. Revisa la dirección y tu red.';
  }
  if (typeof status?.initialized !== 'boolean') return 'En esa dirección no responde Zek.';
  // Los servidores anteriores a este campo hablan la versión 1.
  const theirs = Number.isInteger(status.api) ? status.api : 1;
  if (theirs > api) return 'El servidor usa una versión de Zek más nueva que esta app. Actualiza la app.';
  if (theirs < api) return 'El servidor usa una versión de Zek más antigua que esta app. Hay que actualizar el servidor.';
  return null;
}
