/** Lector y escritor de archivos .env. Todo ocurre en memoria. */

export interface Entry {
  key: string;
  value: string;
}

export interface Parsed {
  entries: Entry[];
  /** Líneas que no se entienden, con su número. Nunca se descartan en silencio. */
  invalid: number[];
}

export const envName = /^[A-Za-z_][A-Za-z0-9_]*$/;

const escapes: Record<string, string> = { n: '\n', r: '\r', t: '\t' };

export function parseEnv(text: string): Parsed {
  const src = text.replace(/^\uFEFF/, '').replaceAll('\r\n', '\n');
  const found = new Map<string, string>();
  const invalid: number[] = [];
  let at = 0;
  let line = 1;

  while (at < src.length) {
    const start = line;
    let eol = src.indexOf('\n', at);
    if (eol < 0) eol = src.length;
    const raw = src.slice(at, eol);
    const head = /^\s*(?:export\s+)?([^\s=#]+)\s*=[ \t]*/.exec(raw);
    if (/^\s*(#|$)/.test(raw)) {
      at = eol + 1;
      line++;
      continue;
    }
    const key = head?.[1] ?? '';
    if (!head || !envName.test(key)) {
      invalid.push(start);
      at = eol + 1;
      line++;
      continue;
    }

    const from = at + head[0].length;
    const quote = src[from];
    if (quote === '"' || quote === "'" || quote === '`') {
      let i = from + 1;
      let value = '';
      while (i < src.length && src[i] !== quote) {
        if (quote === '"' && src[i] === '\\' && i + 1 < src.length) {
          const next = src.charAt(i + 1);
          value += escapes[next] ?? ('"\\$`'.includes(next) ? next : `\\${next}`);
          i += 2;
        } else {
          value += src.charAt(i++);
        }
      }
      const end = src.indexOf('\n', i);
      const rest = src.slice(i + 1, end < 0 ? src.length : end);
      if (i >= src.length || !/^\s*(#.*)?$/.test(rest)) {
        invalid.push(start); // comillas sin cerrar o texto detrás
        at = eol + 1;
        line++;
        continue;
      }
      found.set(key, value);
      line += src.slice(at, end < 0 ? src.length : end).split('\n').length;
      at = end < 0 ? src.length : end + 1;
    } else {
      found.set(key, src.slice(from, eol).replace(/(^|\s)#.*$/, '').trim());
      at = eol + 1;
      line++;
    }
  }
  return { entries: Array.from(found, ([key, value]) => ({ key, value })), invalid };
}

/** Escribe solo las comillas necesarias, y de modo que parseEnv lo lea igual. */
export function formatEnv(entries: Entry[]): string {
  return entries
    .map(({ key, value }) => {
      if (/^[\w./:@%+,=-]*$/.test(value)) return `${key}=${value}\n`;
      if (!/['\n\r]/.test(value)) return `${key}='${value}'\n`;
      const body = value.replace(/[\\"$`]/g, '\\$&').replaceAll('\n', '\\n').replaceAll('\r', '\\r');
      return `${key}="${body}"\n`;
    })
    .join('');
}
