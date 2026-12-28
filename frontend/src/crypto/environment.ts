import { type Bytes, concat, context, fromBase64Url, fromUtf8, random, toBase64Url, toHex, u32, utf8, uuidBytes } from './bytes';
import type { Identity } from './identity';
import { deriveBytes, deriveKey, ecdh, importAes, importX25519, IntegrityError, open, seal, sha256, sign, verify, x25519Public } from './primitives';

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
  const pair = await crypto.subtle.generateKey('X25519', false, ['deriveBits']);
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
  /** Día en que habrá que renovarlo (AAAA-MM-DD), o vacío. */
  renew_at: string;
}

const secretAad = (r: EnvRef, id: string, version: number) =>
  context('zek-v1-secret', ids(r), uuidBytes(id), u32(version), u32(r.keyVersion));

export async function sealSecret(key: CryptoKey, r: EnvRef, id: string, version: number, s: SecretData): Promise<Bytes> {
  const { key: name, value, tags, comment, renew_at } = s;
  return seal(key, utf8(JSON.stringify({ key: name, value, tags, comment, ...(renew_at && { renew_at }) })), secretAad(r, id, version));
}

/** Falla si el servidor cambió el secreto de entorno o rebobinó su versión. */
export async function openSecret(key: CryptoKey, sealed: Bytes, r: EnvRef, id: string, version: number): Promise<SecretData> {
  const raw = await open(key, sealed, secretAad(r, id, version));
  const v = JSON.parse(fromUtf8(raw)) as Partial<SecretData>;
  if (typeof v.key !== 'string' || typeof v.value !== 'string') throw new IntegrityError();
  return { key: v.key, value: v.value, tags: v.tags ?? [], comment: v.comment ?? '', renew_at: v.renew_at ?? '' };
}

// -------------------------------------------------------------- Service Tokens

const tokenAad = (r: EnvRef, publicId: string) => context('zek-v1-token-wrap', ids(r), u32(r.keyVersion), utf8(publicId));

export interface NewToken {
  token: string;
  publicId: string;
  authHash: Bytes;
  wrappedKey: Bytes;
  /** Con ella se le puede dar la clave siguiente al rotar, sin tener el token. */
  publicKey: Bytes;
  signature: Bytes;
}

/** El par X25519 del token sale de wrap_key: el token no cambia de forma. */
const tokenPrivate = (wrapKey: Bytes): Promise<Bytes> => deriveBytes(wrapKey, 'zek-v1-token-x25519');
const tokenKeyMessage = (r: EnvRef, publicKey: Bytes, publicId: string) => context('zek-v1-token-key', ids(r), publicKey, utf8(publicId));

/** El servidor recibe publicId, authHash, wrappedKey y publicKey; nunca wrap_key. */
export async function createToken(id: Identity, envKey: Bytes, r: EnvRef): Promise<NewToken> {
  const publicId = toHex(random(16));
  const auth = toBase64Url(random(32));
  const wrapKey = random(32);
  const wrappedKey = await seal(await importAes(wrapKey), envKey, tokenAad(r, publicId));
  const token = `zek_st_${publicId}.${auth}.${toBase64Url(wrapKey)}`;
  const priv = await tokenPrivate(wrapKey);
  const publicKey = await x25519Public(priv);
  priv.fill(0);
  wrapKey.fill(0);
  return { token, publicId, authHash: await sha256(utf8(auth)), wrappedKey, publicKey, signature: await sign(id.signKey, tokenKeyMessage(r, publicKey, publicId)) };
}

/** Comprueba que la clave pública de un token es la que firmó quien lo creó. */
export const verifyTokenKey = (creator: Bytes, r: EnvRef, publicKey: Bytes, publicId: string, signature: Bytes): Promise<boolean> =>
  verify(creator, tokenKeyMessage(r, publicKey, publicId), signature);

const linkInfo = 'zek-v1-token-link';
const linkAad = (r: EnvRef, publicId: string) => context(linkInfo, ids(r), u32(r.keyVersion), utf8(publicId));

/** Exige a la vez el par del token y la clave de entorno anterior. */
async function linkKey(priv: CryptoKey, peer: Bytes, eph: Bytes, recipient: Bytes, oldKey: Bytes): Promise<CryptoKey> {
  const shared = await ecdh(priv, peer);
  const ikm = concat(shared, oldKey);
  try {
    return await deriveKey(ikm, linkInfo, concat(eph, recipient));
  } finally {
    shared.fill(0);
    ikm.fill(0);
  }
}

/** Lleva un token de oldKey a newKey al rotar. r lleva ya la versión nueva. */
export async function sealTokenLink(recipient: Bytes, oldKey: Bytes, newKey: Bytes, r: EnvRef, publicId: string): Promise<Envelope> {
  const pair = await crypto.subtle.generateKey('X25519', false, ['deriveBits']);
  const eph = new Uint8Array(await crypto.subtle.exportKey('raw', pair.publicKey));
  const k = await linkKey(pair.privateKey, recipient, eph, recipient, oldKey);
  return { ephemeralKey: eph, ciphertext: await seal(k, newKey, linkAad(r, publicId)) };
}

/** Solo lo usa la CLI; aquí sirve para comprobar que las dos cifran igual. */
export async function openTokenLink(token: string, e: Envelope, oldKey: Bytes, r: EnvRef): Promise<Bytes> {
  const [publicId = '', , wrap = ''] = token.replace(/^zek_st_/, '').split('.');
  const priv = await tokenPrivate(fromBase64Url(wrap));
  const k = await linkKey(await importX25519(priv), e.ephemeralKey, e.ephemeralKey, await x25519Public(priv), oldKey);
  return open(k, e.ciphertext, linkAad(r, publicId));
}

export async function openTokenKey(token: string, wrapped: Bytes, r: EnvRef): Promise<Bytes> {
  const [publicId = '', , wrap = ''] = token.replace(/^zek_st_/, '').split('.');
  return open(await importAes(fromBase64Url(wrap)), wrapped, tokenAad(r, publicId));
}

// ---------------------------------------------------------- Valores personales

const personalInfo = 'zek-v1-personal';
const personalAad = (r: EnvRef, user: string, version: number) => context(personalInfo, ids(r), uuidBytes(user), u32(version));

/**
 * Cifra los valores personales para su dueño. Van firmados: el servidor conoce
 * la clave pública y, sin firma, podría fabricar un sobre con sus valores.
 */
export async function sealPersonal(id: Identity, values: Record<string, string>, r: EnvRef, user: string, version: number): Promise<Envelope & { signature: Bytes }> {
  const aad = personalAad(r, user, version);
  const e = await sealTo(id.public.enc, utf8(JSON.stringify({ values })), personalInfo, aad);
  return { ...e, signature: await sign(id.signKey, concat(aad, e.ephemeralKey, e.ciphertext)) };
}

export async function openPersonal(id: Identity, e: Envelope, signature: Bytes, r: EnvRef, user: string, version: number): Promise<Record<string, string>> {
  const aad = personalAad(r, user, version);
  if (!(await verify(id.public.sign, concat(aad, e.ephemeralKey, e.ciphertext), signature))) throw new IntegrityError();
  const v = JSON.parse(fromUtf8(await openEnvelope(id, e, personalInfo, aad))) as { values?: Record<string, string> };
  return v.values ?? {};
}

// --------------------------------------------------------- Propuestas de cambio

const noteAad = (r: EnvRef, change: string) => context('zek-v1-change-note', ids(r), uuidBytes(change), u32(r.keyVersion));

export const sealNote = (key: CryptoKey, r: EnvRef, change: string, note: string): Promise<Bytes> => seal(key, utf8(note), noteAad(r, change));
export const openNote = async (key: CryptoKey, r: EnvRef, change: string, sealed: Bytes): Promise<string> => fromUtf8(await open(key, sealed, noteAad(r, change)));
