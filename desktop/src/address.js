/**
 * Direcciones de servidor. Este módulo no depende de Electron.
 * @typedef {{ origin: string, path: string }} Address
 */

const local = new Set(['localhost', '127.0.0.1', '[::1]']);

/**
 * Entiende lo que alguien pega: un dominio, una dirección completa o un enlace
 * de invitación. De la ruta solo se conserva la de una invitación.
 * @param {string} text
 * @returns {Address}
 */
export function parseAddress(text) {
  const t = text.trim();
  /** @type {URL} */
  let url;
  try {
    url = new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(t) ? t : `https://${t}`);
  } catch {
    throw new Error('Esa dirección no es válida. Ejemplo: zek.tuempresa.com');
  }
  if (url.username || url.password) throw new Error('La dirección no puede llevar usuario ni contraseña.');
  if (url.protocol !== 'https:' && !(url.protocol === 'http:' && local.has(url.hostname))) {
    throw new Error('Zek solo se conecta por HTTPS.');
  }
  const invite = /^\/invite\/[A-Za-z0-9_-]+$/.test(url.pathname);
  return { origin: url.origin, path: invite ? url.pathname + url.hash : '/' };
}
