import { type Bytes, context, random } from './bytes';
import { deriveKey, sha256 } from './primitives';

const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';

export function base32(b: Bytes): string {
  let out = '';
  let acc = 0;
  let bits = 0;
  for (const x of b) {
    acc = (acc << 8) | x;
    bits += 8;
    while (bits >= 5) {
      bits -= 5;
      out += alphabet.charAt((acc >> bits) & 31);
    }
    acc &= (1 << bits) - 1;
  }
  return bits ? out + alphabet.charAt((acc << (5 - bits)) & 31) : out;
}

function unbase32(s: string): Bytes | null {
  const out: number[] = [];
  let acc = 0;
  let bits = 0;
  for (const c of s) {
    const v = alphabet.indexOf(c);
    if (v < 0) return null;
    acc = (acc << 5) | v;
    bits += 5;
    if (bits >= 8) {
      bits -= 8;
      out.push((acc >> bits) & 255);
    }
    acc &= (1 << bits) - 1;
  }
  return acc === 0 ? Uint8Array.from(out) : null;
}

const checksum = async (key: Bytes) => base32(await sha256(context('zek-v1-recovery-checksum', key))).slice(0, 4);

export const newRecoveryKey = (): Bytes => random(32);

export async function formatRecoveryKey(key: Bytes): Promise<string> {
  const s = base32(key) + (await checksum(key));
  return `ZEK-RK-${(s.match(/.{4}/g) ?? []).join('-')}`;
}

/** Acepta la clave sola o el texto completo del kit descargado. */
export async function parseRecoveryKey(text: string): Promise<Bytes> {
  const found = /ZEK[\s-]?RK((?:[\s-]*[A-Z2-7]){56})(?![A-Z2-7])/i.exec(text);
  const s = (found?.[1] ?? text).toUpperCase().replace(/[\s-]/g, '');
  const key = s.length === 56 ? unbase32(s.slice(0, 52)) : null;
  if (!key || (await checksum(key)) !== s.slice(52)) {
    throw new Error('La clave de recuperación no es válida. Revisa que esté completa.');
  }
  return key;
}

export const recoveryKek = (key: Bytes): Promise<CryptoKey> => deriveKey(key, 'zek-v1-recovery-enc');

