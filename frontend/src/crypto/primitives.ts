import { type Bytes, concat, fromBase64Url, random, utf8 } from './bytes';

export class IntegrityError extends Error {
  constructor(message = 'Fallo de integridad: los datos no son auténticos o la clave no corresponde.') {
    super(message);
    this.name = 'IntegrityError';
  }
}

export async function sha256(...parts: Bytes[]): Promise<Bytes> {
  return new Uint8Array(await crypto.subtle.digest('SHA-256', concat(...parts)));
}

const hkdfParams = (salt: Bytes, info: string) => ({ name: 'HKDF', hash: 'SHA-256', salt, info: utf8(info) });
const none = new Uint8Array(0);

/** HKDF-SHA-256 que devuelve bytes. Solo para valores que deben salir. */
export async function deriveBytes(ikm: Bytes, info: string, salt: Bytes = none): Promise<Bytes> {
  const k = await crypto.subtle.importKey('raw', ikm, 'HKDF', false, ['deriveBits']);
  return new Uint8Array(await crypto.subtle.deriveBits(hkdfParams(salt, info), k, 256));
}

/** HKDF-SHA-256 que devuelve una clave AES no extraíble. */
export async function deriveKey(ikm: Bytes, info: string, salt: Bytes = none): Promise<CryptoKey> {
  const k = await crypto.subtle.importKey('raw', ikm, 'HKDF', false, ['deriveKey']);
  return crypto.subtle.deriveKey(hkdfParams(salt, info), k, { name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
}

export const importAes = (raw: Bytes): Promise<CryptoKey> =>
  crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt', 'decrypt']);

/** AES-256-GCM: nonce (12) || cifrado || tag (16). */
export async function seal(key: CryptoKey, plaintext: Bytes, aad: Bytes, nonce: Bytes = random(12)): Promise<Bytes> {
  const ct = await crypto.subtle.encrypt({ name: 'AES-GCM', iv: nonce, additionalData: aad }, key, plaintext);
  return concat(nonce, new Uint8Array(ct));
}

export async function open(key: CryptoKey, sealed: Bytes, aad: Bytes): Promise<Bytes> {
  if (sealed.length < 28) throw new IntegrityError();
  try {
    const iv = sealed.subarray(0, 12);
    return new Uint8Array(await crypto.subtle.decrypt({ name: 'AES-GCM', iv, additionalData: aad }, key, sealed.subarray(12)));
  } catch {
    throw new IntegrityError();
  }
}

// PKCS#8 mínimo (RFC 8410): Web Crypto no importa claves privadas en bruto.
const pkcs8 = (oid: number, raw: Bytes): Bytes =>
  concat(Uint8Array.of(0x30, 0x2e, 0x02, 0x01, 0x00, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, oid, 0x04, 0x22, 0x04, 0x20), raw);

export async function importX25519(raw: Bytes, extractable = false): Promise<CryptoKey> {
  const der = pkcs8(0x6e, raw);
  try {
    return await crypto.subtle.importKey('pkcs8', der, 'X25519', extractable, ['deriveBits']);
  } finally {
    der.fill(0);
  }
}

/** Clave pública que corresponde a una privada, calculada aquí. */
export async function publicFrom(key: CryptoKey): Promise<Bytes> {
  const jwk = await crypto.subtle.exportKey('jwk', key);
  if (!jwk.x) throw new IntegrityError();
  return fromBase64Url(jwk.x);
}

export const x25519Public = async (raw: Bytes): Promise<Bytes> => publicFrom(await importX25519(raw, true));

export async function importEd25519(raw: Bytes, extractable = false): Promise<CryptoKey> {
  const der = pkcs8(0x70, raw);
  try {
    return await crypto.subtle.importKey('pkcs8', der, 'Ed25519', extractable, ['sign']);
  } finally {
    der.fill(0);
  }
}

export async function sign(key: CryptoKey, message: Bytes): Promise<Bytes> {
  return new Uint8Array(await crypto.subtle.sign('Ed25519', key, message));
}

export async function verify(publicKey: Bytes, message: Bytes, signature: Bytes): Promise<boolean> {
  try {
    const k = await crypto.subtle.importKey('raw', publicKey, 'Ed25519', false, ['verify']);
    return await crypto.subtle.verify('Ed25519', k, signature, message);
  } catch {
    return false;
  }
}

export async function ecdh(privateKey: CryptoKey, publicKey: Bytes): Promise<Bytes> {
  try {
    const peer = await crypto.subtle.importKey('raw', publicKey, 'X25519', false, []);
    const shared = new Uint8Array(await crypto.subtle.deriveBits({ name: 'X25519', public: peer }, privateKey, 256));
    // Un punto de orden bajo da un secreto compartido nulo.
    if (shared.every((b) => b === 0)) throw new IntegrityError();
    return shared;
  } catch {
    throw new IntegrityError();
  }
}

/** Comprueba que el navegador tiene todo lo necesario antes de empezar. */
export async function isSupported(): Promise<boolean> {
  try {
    await Promise.all([
      crypto.subtle.generateKey('X25519', false, ['deriveBits']),
      crypto.subtle.generateKey('Ed25519', false, ['sign', 'verify']),
    ]);
    return typeof WebAssembly === 'object';
  } catch {
    return false;
  }
}
