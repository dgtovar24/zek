import { type Bytes, concat, context, fromBase64Url, random, utf8, uuidBytes } from './bytes';
import { deriveKey, importEd25519, importX25519, IntegrityError, open, seal, sha256, sign, verify } from './primitives';

export interface PublicKeys {
  enc: Bytes;
  sign: Bytes;
}

/** Identidad desbloqueada: claves privadas no extraíbles, solo en RAM. */
export interface Identity {
  encKey: CryptoKey;
  signKey: CryptoKey;
  public: PublicKeys;
}

export const newPrivateKeys = (): Bytes => random(64);

async function publicFrom(key: CryptoKey): Promise<Bytes> {
  const jwk = await crypto.subtle.exportKey('jwk', key);
  if (!jwk.x) throw new IntegrityError();
  return fromBase64Url(jwk.x);
}

/**
 * Importa X25519 (32) || semilla Ed25519 (32). Las públicas se calculan a
 * partir de las privadas: nunca se confía en las que dice el servidor.
 */
export async function importIdentity(raw: Bytes): Promise<Identity> {
  if (raw.length !== 64) throw new IntegrityError();
  const enc = raw.subarray(0, 32);
  const sgn = raw.subarray(32);
  const [encPublic, signPublic, encKey, signKey] = await Promise.all([
    importX25519(enc, true).then(publicFrom),
    importEd25519(sgn, true).then(publicFrom),
    importX25519(enc),
    importEd25519(sgn),
  ]);
  return { encKey, signKey, public: { enc: encPublic, sign: signPublic } };
}

type Wrapper = 'zek-v1-user-keys' | 'zek-v1-recovery-keys' | 'zek-v1-passkey-keys';

export const sealPrivateKeys = (key: CryptoKey, raw: Bytes, username: string, use: Wrapper): Promise<Bytes> =>
  seal(key, raw, context(use, utf8(username)));

export const openPrivateKeys = (key: CryptoKey, wrapped: Bytes, username: string, use: Wrapper): Promise<Bytes> =>
  open(key, wrapped, context(use, utf8(username)));

/** Entrada de la extensión PRF. Es pública: la salida depende de cada passkey. */
export const prfInput = utf8('zek-v1-passkey-prf');
export const passkeyKey = (prfOutput: Bytes): Promise<CryptoKey> => deriveKey(prfOutput, 'zek-v1-passkey-enc');

const identityMessage = (p: PublicKeys, username: string) => context('zek-v1-identity', p.enc, p.sign, utf8(username));

export const signIdentity = (id: Identity, username: string): Promise<Bytes> => sign(id.signKey, identityMessage(id.public, username));

export const verifyIdentity = (p: PublicKeys, username: string, signature: Bytes): Promise<boolean> =>
  verify(p.sign, identityMessage(p, username), signature);

/** Huella legible: seis grupos de cinco dígitos. */
export async function fingerprint(p: PublicKeys, username: string): Promise<string> {
  const h = await sha256(p.enc, p.sign, utf8(username));
  return Array.from({ length: 6 }, (_, i) => {
    const n = h.subarray(i * 5, i * 5 + 5).reduce((acc, b) => (acc * 256n) + BigInt(b), 0n);
    return String(n % 100000n).padStart(5, '0');
  }).join(' ');
}

const pinMessage = (owner: string, subject: string, p: PublicKeys, verified: boolean) =>
  context('zek-v1-pin', uuidBytes(owner), uuidBytes(subject), p.enc, p.sign, Uint8Array.of(verified ? 1 : 0));

export const signPin = (id: Identity, owner: string, subject: string, p: PublicKeys, verified: boolean): Promise<Bytes> =>
  sign(id.signKey, pinMessage(owner, subject, p, verified));

export const verifyPin = (own: PublicKeys, owner: string, subject: string, p: PublicKeys, verified: boolean, sig: Bytes): Promise<boolean> =>
  verify(own.sign, pinMessage(owner, subject, p, verified), sig);

/** Prueba de posesión en /recover, ligada a las credenciales nuevas. */
export async function signRecovery(id: Identity, challenge: Bytes, ...parts: Bytes[]): Promise<Bytes> {
  return sign(id.signKey, context('zek-v1-recover', challenge, await sha256(concat(...parts))));
}
