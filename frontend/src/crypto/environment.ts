import { type Bytes, concat, context, fromBase64Url, fromUtf8, random, toBase64Url, toHex, u32, utf8, uuidBytes } from './bytes';
import type { Identity } from './identity';
import { deriveKey, ecdh, importAes, IntegrityError, open, seal, sha256, sign, verify } from './primitives';

/** Bloque cifrado para el dueño de una clave X25519. */
export interface Envelope {
  ephemeralKey: Bytes;
  ciphertext: Bytes;
}

async function envelopeKey(priv: CryptoKey, peer: Bytes, eph: Bytes, recipient: Bytes, info: string): Promise<CryptoKey> {
  const shared = await ecdh(priv, peer);
  try {
    return await deriveKey(shared, info, concat(eph, recipient));
  } finally {
    shared.fill(0);
  }
}

export async function sealTo(recipient: Bytes, plaintext: Bytes, info: string, aad: Bytes): Promise<Envelope> {
  const pair = (await crypto.subtle.generateKey('X25519', false, ['deriveBits'])) as CryptoKeyPair;
  const eph = new Uint8Array(await crypto.subtle.exportKey('raw', pair.publicKey));
  const k = await envelopeKey(pair.privateKey, recipient, eph, recipient, info);
  return { ephemeralKey: eph, ciphertext: await seal(k, plaintext, aad) };
}

export async function openEnvelope(id: Pick<Identity, 'encKey' | 'public'>, e: Envelope, info: string, aad: Bytes): Promise<Bytes> {
  return open(await envelopeKey(id.encKey, e.ephemeralKey, e.ephemeralKey, id.public.enc, info), e.ciphertext, aad);
}

/** Entorno concreto con una versión de clave concreta. */
export interface EnvRef {
  org: string;
  project: string;
  env: string;
  keyVersion: number;
}

const ids = (r: EnvRef) => concat(uuidBytes(r.org), uuidBytes(r.project), uuidBytes(r.env));

// ------------------------------------------------------------ Claves envueltas

const wrapAad = (r: EnvRef, user: string) => context('zek-v1-env-wrap', ids(r), uuidBytes(user), u32(r.keyVersion));
const wrapMessage = (r: EnvRef, user: string, recipient: Bytes, e: Envelope) =>
  concat(wrapAad(r, user), recipient, e.ephemeralKey, e.ciphertext);

export const newEnvKey = (): Bytes => random(32);

export async function wrapEnvKey(id: Identity, envKey: Bytes, r: EnvRef, user: string, recipient: Bytes): Promise<Envelope & { signature: Bytes }> {
  const e = await sealTo(recipient, envKey, 'zek-v1-key-wrap', wrapAad(r, user));
  return { ...e, signature: await sign(id.signKey, wrapMessage(r, user, recipient, e)) };
}

/** Comprueba quién firmó el sobre y recupera los bytes de la EnvironmentKey. */
export async function unwrapEnvKey(id: Identity, e: Envelope, signature: Bytes, signer: Bytes, r: EnvRef, user: string): Promise<Bytes> {
  if (!(await verify(signer, wrapMessage(r, user, id.public.enc, e), signature))) throw new IntegrityError();
  const raw = await openEnvelope(id, e, 'zek-v1-key-wrap', wrapAad(r, user));
  if (raw.length !== 32) throw new IntegrityError();
  return raw;
}

// -------------------------------------------------------------------- Secretos

export interface SecretData {
  key: string;
  value: string;
  tags: string[];
  comment: string;
}

const secretAad = (r: EnvRef, id: string, version: number) =>
  context('zek-v1-secret', ids(r), uuidBytes(id), u32(version), u32(r.keyVersion));

export async function sealSecret(key: CryptoKey, r: EnvRef, id: string, version: number, s: SecretData): Promise<Bytes> {
  const { key: name, value, tags, comment } = s;
  return seal(key, utf8(JSON.stringify({ key: name, value, tags, comment })), secretAad(r, id, version));
}

/** Falla si el servidor cambió el secreto de entorno o rebobinó su versión. */
export async function openSecret(key: CryptoKey, sealed: Bytes, r: EnvRef, id: string, version: number): Promise<SecretData> {
  const raw = await open(key, sealed, secretAad(r, id, version));
  const v = JSON.parse(fromUtf8(raw)) as Partial<SecretData>;
  if (typeof v.key !== 'string' || typeof v.value !== 'string') throw new IntegrityError();
  return { key: v.key, value: v.value, tags: v.tags ?? [], comment: v.comment ?? '' };
}

// -------------------------------------------------------------- Service Tokens

const tokenAad = (r: EnvRef, publicId: string) => context('zek-v1-token-wrap', ids(r), u32(r.keyVersion), utf8(publicId));

export interface NewToken {
  token: string;
  publicId: string;
  authHash: Bytes;
  wrappedKey: Bytes;
}

/** El servidor recibe publicId, authHash y wrappedKey; nunca wrap_key. */
export async function createToken(envKey: Bytes, r: EnvRef): Promise<NewToken> {
  const publicId = toHex(random(16));
  const auth = toBase64Url(random(32));
  const wrapKey = random(32);
  const wrappedKey = await seal(await importAes(wrapKey), envKey, tokenAad(r, publicId));
  const token = `zek_st_${publicId}.${auth}.${toBase64Url(wrapKey)}`;
  wrapKey.fill(0);
  return { token, publicId, authHash: await sha256(utf8(auth)), wrappedKey };
}

export async function openTokenKey(token: string, wrapped: Bytes, r: EnvRef): Promise<Bytes> {
  const [publicId = '', , wrap = ''] = token.replace(/^zek_st_/, '').split('.');
  return open(await importAes(fromBase64Url(wrap)), wrapped, tokenAad(r, publicId));
}
