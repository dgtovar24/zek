// Cifra una línea de .env con el formato de secreto de Zek (docs/zek_crypto_protocol.md):
// AES-256-GCM, nonce ‖ cifrado ‖ etiqueta, con un AAD que ata el bloque a su sitio.
const utf8 = new TextEncoder();
const random = (n) => crypto.getRandomValues(new Uint8Array(n));
const u32 = (n) => new Uint8Array(new Uint32Array([n]).buffer).reverse();

function concat(...parts) {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
}

export function parse(text) {
  return text.split('\n').flatMap((line) => {
    const m = /^\s*(?:export\s+)?([A-Za-z_]\w*)=(.*)$/.exec(line);
    return m ? [{ key: m[1], value: m[2].trim() }] : [];
  });
}

// Una clave de entorno que solo vive en esta pestaña.
export async function createSealer() {
  const envKey = await crypto.subtle.importKey('raw', random(32), 'AES-GCM', false, ['encrypt']);
  const place = random(48); // organización, proyecto y entorno
  const ids = [];
  return async ({ key, value }, i) => {
    ids[i] ??= random(16);
    const nonce = random(12);
    const additionalData = concat(utf8.encode('zek-v1-secret\0'), place, ids[i], u32(1), u32(1));
    const plain = utf8.encode(JSON.stringify({ key, value, tags: [], comment: '' }));
    const sealed = await crypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce, additionalData }, envKey, plain);
    return concat(nonce, new Uint8Array(sealed));
  };
}
