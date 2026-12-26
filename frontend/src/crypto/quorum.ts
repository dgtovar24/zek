import { combine, split } from 'shamir-secret-sharing';
import { type Bytes, concat, context, equal, fromBase64Url, random, u32, uuidBytes } from './bytes';
import { type Envelope, type EnvRef, openEnvelope, sealTo } from './environment';
import type { Identity, PublicKeys } from './identity';
import { importX25519, IntegrityError, sign, verify } from './primitives';

/**
 * Recuperación corporativa por quórum. La clave privada de recuperación existe
 * solo mientras se divide y mientras se usa; nadie la guarda entera.
 */

const recoveryMessage = (org: string, id: string, publicKey: Bytes, threshold: number) =>
  context('zek-v1-org-recovery', uuidBytes(org), uuidBytes(id), publicKey, u32(threshold));
const shareAad = (org: string, id: string, custodian: string) =>
  context('zek-v1-recovery-share', uuidBytes(org), uuidBytes(id), uuidBytes(custodian));
const releaseAad = (org: string, request: string, requester: string) =>
  context('zek-v1-recovery-release', uuidBytes(org), uuidBytes(request), uuidBytes(requester));
const envAad = (r: EnvRef, id: string) =>
  context('zek-v1-recovery-env', concat(uuidBytes(r.org), uuidBytes(id), uuidBytes(r.project), uuidBytes(r.env)), u32(r.keyVersion));

async function recoveryIdentity(raw: Bytes): Promise<Pick<Identity, 'encKey' | 'public'>> {
  const { x } = await crypto.subtle.exportKey('jwk', await importX25519(raw, true));
  if (!x) throw new IntegrityError();
  return { encKey: await importX25519(raw), public: { enc: fromBase64Url(x), sign: new Uint8Array(0) } };
}

export async function createQuorum(id: Identity, org: string, recoveryId: string, threshold: number, custodians: { id: string; enc: Bytes }[]) {
  const raw = random(32);
  try {
    const publicKey = (await recoveryIdentity(raw)).public.enc;
    const parts = await split(raw, custodians.length, threshold);
    const shares = await Promise.all(
      custodians.map(async (c, i) => {
        const part = new Uint8Array(parts[i] ?? []);
        const e = await sealTo(c.enc, part, 'zek-v1-share-wrap', shareAad(org, recoveryId, c.id));
        part.fill(0);
        return { custodian: c.id, ...e };
      }),
    );
    for (const p of parts) p.fill(0);
    return { publicKey, shares, signature: await sign(id.signKey, recoveryMessage(org, recoveryId, publicKey, threshold)) };
  } finally {
    raw.fill(0);
  }
}

export const verifyQuorum = (creator: PublicKeys, org: string, id: string, publicKey: Bytes, threshold: number, sig: Bytes): Promise<boolean> =>
  verify(creator.sign, recoveryMessage(org, id, publicKey, threshold), sig);

export const wrapForQuorum = (publicKey: Bytes, envKey: Bytes, r: EnvRef, recoveryId: string): Promise<Envelope> =>
  sealTo(publicKey, envKey, 'zek-v1-recovery-wrap', envAad(r, recoveryId));

/** Un custodio abre su fragmento y lo vuelve a cifrar para quien lo solicita. */
export async function releaseShare(id: Identity, share: Envelope, org: string, recoveryId: string, me: string, request: string, requester: { id: string; enc: Bytes }): Promise<Envelope> {
  const raw = await openEnvelope(id, share, 'zek-v1-share-wrap', shareAad(org, recoveryId, me));
  try {
    return await sealTo(requester.enc, raw, 'zek-v1-share-wrap', releaseAad(org, request, requester.id));
  } finally {
    raw.fill(0);
  }
}

/** Reconstruye la clave con los fragmentos y abre las claves de entorno. */
export async function recoverEnvKeys(id: Identity, me: string, org: string, recoveryId: string, request: string, publicKey: Bytes, shares: Envelope[], wraps: (Envelope & { ref: EnvRef })[]): Promise<Bytes[]> {
  const parts = await Promise.all(shares.map((s) => openEnvelope(id, s, 'zek-v1-share-wrap', releaseAad(org, request, me))));
  const raw = new Uint8Array(await combine(parts));
  try {
    const rec = await recoveryIdentity(raw);
    if (!equal(rec.public.enc, publicKey)) throw new IntegrityError('Los fragmentos no reconstruyen la clave de recuperación.');
    return await Promise.all(wraps.map((w) => openEnvelope(rec, w, 'zek-v1-recovery-wrap', envAad(w.ref, recoveryId))));
  } finally {
    raw.fill(0);
    for (const p of parts) p.fill(0);
  }
}
