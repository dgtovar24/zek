import { v7 as uuidv7 } from 'uuid';
import {
  type Bytes, concat, createToken, type EnvRef, equal, fingerprint, fromBase64, importAes, IntegrityError, newEnvKey, openNote, openPersonal, openSecret, type PublicKeys,
  releaseShare, sealNote, sealPersonal, sealSecret, sealTokenLink, type SecretData, signPin, toBase64, unwrapEnvKey, verifyIdentity, verifyPin, verifyQuorum, verifyTokenKey,
  wrapEnvKey, wrapForQuorum,
} from '../crypto';
import { type TrustRequest, useUi } from '../stores/ui';
import { requireIdentity } from '../stores/vault';
import { api, ApiError } from './client';
import { queryClient, VAULT } from './query';
import type { B64, BatchDto, ChangeDto, Environment, Me, Member, Person, PersonalDto, Pin, Quorum, SecretDto, Signer, TrashDto, VersionDto, WrapDto } from './types';

/** La clave pública de una persona no es la que este usuario fijó. */
export class KeyChangedError extends Error {
  constructor(readonly username: string) {
    super(`La clave pública de ${username} ha cambiado. Puede que alguien haya manipulado el servidor. No se ha compartido ninguna clave.`);
    this.name = 'KeyChangedError';
  }
}

const me = (): Promise<Me> => {
  const user = queryClient.getQueryData<Me | null>(['me']);
  return user ? Promise.resolve(user) : Promise.reject(new ApiError(401, 'unauthorized', 'Inicia sesión para continuar.'));
};

export const publicKeys = (p: { enc_public_key: B64; sign_public_key: B64 }): PublicKeys => ({
  enc: fromBase64(p.enc_public_key),
  sign: fromBase64(p.sign_public_key),
});

// ------------------------------------------------------------- Huellas fijadas

export type Trust = 'self' | 'verified' | 'seen' | 'new';

async function loadPins(): Promise<Map<string, { keys: Bytes; verified: boolean }>> {
  const [user, pins] = await Promise.all([me(), queryClient.query({ queryKey: ['pins'], queryFn: () => api<Pin[]>('GET', '/me/pins') })]);
  const own = requireIdentity().public;
  const out = new Map<string, { keys: Bytes; verified: boolean }>();
  for (const p of pins) {
    const keys = fromBase64(p.public_keys);
    const pk = { enc: keys.slice(0, 32), sign: keys.slice(32) };
    if (!(await verifyPin(own, user.id, p.subject_id, pk, p.verified, fromBase64(p.signature)))) {
      throw new IntegrityError('Alguien alteró tu lista de huellas verificadas.');
    }
    out.set(p.subject_id, { keys, verified: p.verified });
  }
  return out;
}

/** Compara la clave que entrega el servidor con la que se fijó la primera vez. */
export async function trustOf(p: Signer): Promise<Trust> {
  const user = await me();
  const keys = publicKeys(p);
  const both = concat(keys.enc, keys.sign);
  if (p.id === user.id) {
    const own = requireIdentity().public;
    if (!equal(both, concat(own.enc, own.sign))) throw new KeyChangedError(p.username);
    return 'self';
  }
  const pin = (await loadPins()).get(p.id);
  if (!pin) return 'new';
  if (!equal(pin.keys, both)) throw new KeyChangedError(p.username);
  return pin.verified ? 'verified' : 'seen';
}

export const asSigner = (p: Person): Signer => ({ id: p.user_id, username: p.username, enc_public_key: p.enc_public_key, sign_public_key: p.sign_public_key });

/** Comprueba el certificado autofirmado además de la huella fijada. */
export async function checkPerson(p: Person): Promise<Trust> {
  if (!(await verifyIdentity(publicKeys(p), p.username, fromBase64(p.identity_signature)))) throw new KeyChangedError(p.username);
  return trustOf(asSigner(p));
}

/** Clave pública de alguien que va a recibir una clave, ya comprobada. */
export async function trustedKey(p: Person, role: TrustRequest['role'] = 'recipient'): Promise<Bytes> {
  await checkPerson(p);
  await ensureTrusted(asSigner(p), role);
  return fromBase64(p.enc_public_key);
}

export async function pinPeople(people: Signer[], verified: boolean): Promise<void> {
  if (people.length === 0) return;
  const user = await me();
  const id = requireIdentity();
  const pins = await Promise.all(
    people.map(async (p) => {
      const k = publicKeys(p);
      return { subject_id: p.id, public_keys: toBase64(concat(k.enc, k.sign)), verified, signature: toBase64(await signPin(id, user.id, p.id, k, verified)) };
    }),
  );
  await api('PUT', '/me/pins', { pins });
  await queryClient.invalidateQueries({ queryKey: ['pins'] });
  await queryClient.invalidateQueries({ queryKey: [VAULT, 'trust'] });
}

export class NotTrustedError extends Error {
  constructor(readonly username: string) {
    super(`No has confirmado la huella de ${username}. No se ha usado ninguna clave.`);
    this.name = 'NotTrustedError';
  }
}

const asking = new Map<string, Promise<void>>();

/**
 * Nadie entra en la lista de confianza en silencio: un servidor comprometido
 * podría inventarse a una persona para colar o llevarse una clave.
 */
export async function ensureTrusted(p: Signer, role: TrustRequest['role']): Promise<void> {
  if ((await trustOf(p)) !== 'new') return;
  const pending = asking.get(p.id);
  if (pending) return pending;
  const ask = (async () => {
    const print = await fingerprint(publicKeys(p), p.username);
    const choice = await new Promise<'verified' | 'seen' | null>((answer) => useUi.getState().askTrust({ role, username: p.username, fingerprint: print, answer }));
    if (!choice) throw new NotTrustedError(p.username);
    await pinPeople([p], choice === 'verified');
  })().finally(() => asking.delete(p.id));
  asking.set(p.id, ask);
  return ask;
}

/**
 * Da por comprobada a la persona que invitó si su clave coincide con la huella
 * del enlace. Esa parte del enlace no llega nunca al servidor, así que este no
 * puede hacerse pasar por ella. Devuelve si coincide.
 */
export async function pinInviter(inviter: Signer, anchor: string): Promise<boolean> {
  if ((await fingerprint(publicKeys(inviter), inviter.username)).replaceAll(' ', '') !== anchor) return false;
  if ((await trustOf(inviter)) !== 'self') await pinPeople([inviter], true);
  return true;
}

// ----------------------------------------------------------- Claves de entorno

/** Versión más alta vista en esta pestaña de cada clave y de cada secreto. */
const newest = new Map<string, number>();

/** El AAD impide mezclar versiones; esto, que el servidor retroceda a una vieja. */
function rejectRollback(id: string, version: number): void {
  if (version < (newest.get(id) ?? 0)) throw new IntegrityError('El servidor ha devuelto una versión anterior a la que ya habías visto.');
  newest.set(id, version);
}

/** Abre la clave de entorno tras comprobar a quien la firmó. */
async function openEnvKey(ref: EnvRef, w: WrapDto): Promise<Bytes> {
  if (w.key_version !== ref.keyVersion) throw new IntegrityError();
  rejectRollback(ref.env, ref.keyVersion);
  const user = await me();
  await ensureTrusted(w.signer, 'signer');
  const envelope = { ephemeralKey: fromBase64(w.ephemeral_key), ciphertext: fromBase64(w.ciphertext) };
  return unwrapEnvKey(requireIdentity(), envelope, fromBase64(w.signature), fromBase64(w.signer.sign_public_key), ref, user.id);
}

const wrapDto = async (ref: EnvRef, raw: Bytes, user: string, enc: Bytes) => {
  const w = await wrapEnvKey(requireIdentity(), raw, ref, user, enc);
  return { environment_id: ref.env, user_id: user, ephemeral_key: toBase64(w.ephemeralKey), ciphertext: toBase64(w.ciphertext), signature: toBase64(w.signature) };
};

export const getQuorum = (org: string): Promise<Quorum | { enabled: false }> =>
  queryClient.query({ queryKey: ['quorum', org], queryFn: () => api('GET', `/orgs/${org}/recovery`) });

/**
 * El quórum solo se usa si lo firmó alguien de confianza: si no, el servidor
 * podría colar una clave de recuperación propia y leerlo todo.
 */
export async function checkQuorum(org: string, q: Quorum): Promise<Bytes> {
  const key = fromBase64(q.public_key);
  const ok = await verifyQuorum(publicKeys(q.created_by), org, q.id, key, q.threshold, fromBase64(q.signature));
  if (!ok) throw new IntegrityError('La clave de recuperación de la organización no es auténtica.');
  await ensureTrusted(q.created_by, 'quorum');
  return key;
}

async function quorumWrap(ref: EnvRef, raw: Bytes) {
  const q = await getQuorum(ref.org);
  if (!q.enabled) return null;
  const e = await wrapForQuorum(await checkQuorum(ref.org, q), raw, ref, q.id);
  return { recovery_id: q.id, ephemeral_key: toBase64(e.ephemeralKey), ciphertext: toBase64(e.ciphertext) };
}

export interface EnvDraft {
  name: string;
  slug: string;
  protected: boolean;
  require_approval?: boolean;
}

/** Genera la clave de un entorno nuevo y la envuelve para quien lo crea. */
export async function prepareEnvironment(org: string, project: string, draft: EnvDraft) {
  const user = await me();
  const ref: EnvRef = { org, project, env: uuidv7(), keyVersion: 1 };
  const raw = newEnvKey();
  try {
    return { id: ref.env, ...draft, wrap: await wrapDto(ref, raw, user.id, requireIdentity().public.enc), recovery_wrap: await quorumWrap(ref, raw) };
  } finally {
    raw.fill(0);
  }
}

export async function createProject(org: string, name: string, description: string, envs: EnvDraft[]): Promise<string> {
  const id = uuidv7();
  const environments = await Promise.all(envs.map((e) => prepareEnvironment(org, id, e)));
  await api('POST', `/orgs/${org}/projects`, { id, name, description, environments });
  return id;
}

// -------------------------------------------------------------------- Secretos

export interface Secret extends SecretData {
  id: string;
  version: number;
  author: string;
  authorType: 'user' | 'token';
  createdAt: string;
  updatedAt: string;
}

export interface OpenEnvironment {
  ref: EnvRef;
  /** No extraíble. */
  key: CryptoKey;
  secrets: Secret[];
  /** Secretos que no superan la autenticación: posible manipulación. */
  damaged: string[];
}

const envPath = (org: string, project: string, env: string) => `/orgs/${org}/projects/${project}/environments/${env}`;

interface EnvelopeResponse {
  key_version: number;
  wrap: WrapDto;
  secrets: SecretDto[];
}

async function withRawKey<T>(org: string, project: string, env: string, fn: (raw: Bytes, ref: EnvRef, r: EnvelopeResponse) => Promise<T>): Promise<T> {
  const r = await api<EnvelopeResponse>('GET', `${envPath(org, project, env)}/secrets`);
  const ref: EnvRef = { org, project, env, keyVersion: r.key_version };
  const raw = await openEnvKey(ref, r.wrap);
  try {
    return await fn(raw, ref, r);
  } finally {
    raw.fill(0);
  }
}

export const openEnvironment = (org: string, project: string, env: string): Promise<OpenEnvironment> =>
  withRawKey(org, project, env, async (raw, ref, r) => {
    const key = await importAes(raw);
    const damaged: string[] = [];
    const secrets: Secret[] = [];
    await Promise.all(
      r.secrets.map(async (s) => {
        try {
          rejectRollback(s.id, s.version);
          const data = await openSecret(key, fromBase64(s.ciphertext), ref, s.id, s.version);
          secrets.push({ ...data, id: s.id, version: s.version, author: s.author, authorType: s.author_type, createdAt: s.created_at, updatedAt: s.updated_at });
        } catch {
          damaged.push(s.id);
        }
      }),
    );
    secrets.sort((a, b) => a.key.localeCompare(b.key) || a.id.localeCompare(b.id));
    return { ref, key, secrets, damaged };
  });

export interface Changes {
  create?: SecretData[];
  update?: { id: string; version: number; data: SecretData }[];
  /** A la papelera. */
  remove?: string[];
  /** De la papelera. */
  restore?: string[];
}

async function sealBatch(env: OpenEnvironment, c: Changes, confirm: string): Promise<BatchDto> {
  const { ref, key } = env;
  const seal = async (id: string, version: number, d: SecretData) => toBase64(await sealSecret(key, ref, id, version, d));
  const create = await Promise.all((c.create ?? []).map(async (d) => { const id = uuidv7(); return { id, ciphertext: await seal(id, 1, d) }; }));
  const update = await Promise.all((c.update ?? []).map(async (u) => ({ id: u.id, version: u.version + 1, ciphertext: await seal(u.id, u.version + 1, u.data) })));
  return { key_version: ref.keyVersion, confirm, create, update, delete: c.remove ?? [], restore: c.restore ?? [] };
}

const pathOf = ({ org, project, env }: EnvRef) => envPath(org, project, env);

export const saveSecrets = async (env: OpenEnvironment, c: Changes, confirm: string): Promise<void> =>
  api('POST', `${pathOf(env.ref)}/secrets`, await sealBatch(env, c, confirm));

export interface SecretVersion {
  version: number;
  author: string;
  createdAt: string;
  data: SecretData | null;
}

export async function loadVersions(env: OpenEnvironment, id: string): Promise<SecretVersion[]> {
  const { ref, key } = env;
  const rows = await api<VersionDto[]>('GET', `${envPath(ref.org, ref.project, ref.env)}/secrets/${id}/versions`);
  return Promise.all(
    rows.map(async (v) => ({
      version: v.version,
      author: v.author,
      createdAt: v.created_at,
      data: await openSecret(key, fromBase64(v.ciphertext), { ...ref, keyVersion: v.key_version }, id, v.version).catch(() => null),
    })),
  );
}

// -------------------------------------------------------------------- Papelera

export interface Trashed {
  id: string;
  key: string;
  deletedAt: string;
  deletedBy: string;
  purgeAt: string;
}

/** Los secretos borrados, el último primero. Los dañados se omiten. */
export async function loadTrash(env: OpenEnvironment): Promise<Trashed[]> {
  const rows = await api<TrashDto[]>('GET', `${pathOf(env.ref)}/trash`);
  const out = await Promise.all(
    rows.map(async (s) => {
      const data = await openSecret(env.key, fromBase64(s.ciphertext), env.ref, s.id, s.version).catch(() => null);
      return data ? [{ id: s.id, key: data.key, deletedAt: s.deleted_at, deletedBy: s.deleted_by, purgeAt: s.purge_at }] : [];
    }),
  );
  return out.flat().sort((a, b) => b.deletedAt.localeCompare(a.deletedAt));
}

export const purgeTrash = (ref: EnvRef, ids: string[], confirm: string): Promise<void> => api('POST', `${pathOf(ref)}/trash/purge`, { ids, confirm });

// ---------------------------------------------------------- Propuestas de cambio

export async function proposeSecrets(env: OpenEnvironment, c: Changes, note: string): Promise<void> {
  const id = uuidv7();
  const batch = await sealBatch(env, c, '');
  await api('POST', `${pathOf(env.ref)}/changes`, { id, note: note ? toBase64(await sealNote(env.key, env.ref, id, note)) : null, batch });
}

export interface ProposedItem {
  id: string;
  kind: 'create' | 'update' | 'delete' | 'restore';
  key: string;
  before: SecretData | null;
  after: SecretData | null;
  /** El secreto cambió después de la propuesta: ya no se puede aplicar. */
  stale: boolean;
}

export interface Proposal {
  id: string;
  authorId: string;
  author: string;
  createdAt: string;
  note: string;
  items: ProposedItem[];
}

/** Descifra las propuestas abiertas y las compara con lo que hay ahora. */
export async function loadChanges(env: OpenEnvironment): Promise<Proposal[]> {
  const { ref, key } = env;
  const rows = await api<ChangeDto[]>('GET', `${pathOf(ref)}/changes`);
  const trash = rows.some((c) => c.batch.restore?.length) ? await loadTrash(env) : [];
  const now = new Map(env.secrets.map((s) => [s.id, s]));
  return Promise.all(
    rows.map(async (c) => {
      if (c.key_version !== ref.keyVersion || c.batch.key_version !== ref.keyVersion) throw new IntegrityError();
      const items = await Promise.all<ProposedItem>([
        ...(c.batch.create ?? []).map(async (s) => {
          const after = await openSecret(key, fromBase64(s.ciphertext), ref, s.id, 1);
          return { id: s.id, kind: 'create' as const, key: after.key, before: null, after, stale: env.secrets.some((x) => x.key === after.key) };
        }),
        ...(c.batch.update ?? []).map(async (s) => {
          const after = await openSecret(key, fromBase64(s.ciphertext), ref, s.id, s.version);
          const before = now.get(s.id);
          return { id: s.id, kind: 'update' as const, key: before?.key ?? after.key, before: before ?? null, after, stale: before?.version !== s.version - 1 };
        }),
        ...(c.batch.delete ?? []).map((id) => {
          const before = now.get(id);
          return Promise.resolve({ id, kind: 'delete' as const, key: before?.key ?? 'Secreto que ya no existe', before: before ?? null, after: null, stale: !before });
        }),
        ...(c.batch.restore ?? []).map((id) => {
          const old = trash.find((t) => t.id === id);
          return Promise.resolve({ id, kind: 'restore' as const, key: old?.key ?? 'Secreto que ya no está en la papelera', before: null, after: null, stale: !old || env.secrets.some((x) => x.key === old.key) });
        }),
      ]);
      const note = c.note ? await openNote(key, ref, c.id, fromBase64(c.note)) : '';
      return { id: c.id, authorId: c.proposed_by, author: c.proposed_name, createdAt: c.created_at, note, items };
    }),
  );
}

export const approveChange = (ref: EnvRef, id: string, confirm: string): Promise<void> => api('POST', `${pathOf(ref)}/changes/${id}/approve`, { confirm });
/** La retira su autor o la rechaza otra persona. */
export const closeChange = (ref: EnvRef, id: string): Promise<void> => api('POST', `${pathOf(ref)}/changes/${id}/close`);

// ---------------------------------------------------------- Valores personales

export interface Personal {
  version: number;
  values: Record<string, string>;
}

/** Valores que solo ve esta persona y que sustituyen a los del equipo en su equipo. */
export async function loadPersonal(org: string, project: string, env: string): Promise<Personal> {
  const p = await api<PersonalDto>('GET', `${envPath(org, project, env)}/personal`);
  rejectRollback(`personal ${env}`, p.version);
  if (p.version === 0) return { version: 0, values: {} };
  const e = { ephemeralKey: fromBase64(p.ephemeral_key), ciphertext: fromBase64(p.ciphertext) };
  // El sobre no depende de la clave del entorno: rotarla no lo toca.
  const values = await openPersonal(requireIdentity(), e, fromBase64(p.signature), { org, project, env, keyVersion: 0 }, (await me()).id, p.version);
  return { version: p.version, values };
}

export async function savePersonal(org: string, project: string, env: string, now: Personal, values: Record<string, string>): Promise<void> {
  const version = now.version + 1;
  const s = await sealPersonal(requireIdentity(), values, { org, project, env, keyVersion: 0 }, (await me()).id, version);
  await api('PUT', `${envPath(org, project, env)}/personal`, { version, ephemeral_key: toBase64(s.ephemeralKey), ciphertext: toBase64(s.ciphertext), signature: toBase64(s.signature) });
}

// -------------------------------------------------------------------- Rotación

interface RotationMaterial {
  key_version: number;
  wrap: WrapDto;
  versions: { id: string; version: number; key_version: number; ciphertext: B64; current: boolean }[];
  holders: string[];
  tokens: { id: string; public_id: string; name: string; enc_public_key: B64 | null; key_signature: B64 | null; signer: Signer | null }[];
}

export interface Rotated {
  payload: unknown;
  /** Claves que se podían leer con la clave retirada. */
  exposed: string[];
  /** Service Tokens que dejan de funcionar. */
  revoked: string[];
}

export interface RotationOptions {
  /** Quién pierde el acceso. Sus tokens los revoca el servidor. */
  exclude?: string;
  revokeTokens?: boolean;
}

/** Da la clave nueva a un Service Token, si quien lo creó responde de su clave pública. */
async function linkToken(t: RotationMaterial['tokens'][number], from: EnvRef, to: EnvRef, oldRaw: Bytes, newRaw: Bytes) {
  if (!t.signer || !t.enc_public_key || !t.key_signature) return null;
  const pub = fromBase64(t.enc_public_key);
  if (!(await verifyTokenKey(fromBase64(t.signer.sign_public_key), from, pub, t.public_id, fromBase64(t.key_signature)))) return null;
  await ensureTrusted(t.signer, 'signer');
  const e = await sealTokenLink(pub, oldRaw, newRaw, to, t.public_id);
  return { id: t.id, ephemeral_key: toBase64(e.ephemeralKey), ciphertext: toBase64(e.ciphertext) };
}

/**
 * Genera la clave v(n+1), vuelve a cifrar todas las versiones y la envuelve
 * para quienes la conservan. Todo ocurre en este navegador.
 */
export async function prepareRotation(org: string, project: string, env: string, members: Member[], { exclude, revokeTokens }: RotationOptions = {}): Promise<Rotated> {
  const m = await api<RotationMaterial>('GET', `${envPath(org, project, env)}/rotation`);
  const user = await me();
  const from: EnvRef = { org, project, env, keyVersion: m.key_version };
  const to: EnvRef = { ...from, keyVersion: m.key_version + 1 };
  const oldRaw = await openEnvKey(from, m.wrap);
  const newRaw = newEnvKey();
  try {
    const [oldKey, newKey] = await Promise.all([importAes(oldRaw), importAes(newRaw)]);
    const exposed = new Set<string>();
    const secrets = await Promise.all(
      m.versions.map(async (v) => {
        const data = await openSecret(oldKey, fromBase64(v.ciphertext), from, v.id, v.version);
        exposed.add(data.key);
        return { id: v.id, version: v.version, ciphertext: toBase64(await sealSecret(newKey, to, v.id, v.version, data)) };
      }),
    );
    const wraps = await Promise.all(
      m.holders
        .filter((id) => id !== exclude)
        .map(async (id) => {
          if (id === user.id) return wrapDto(to, newRaw, id, requireIdentity().public.enc);
          const p = members.find((x) => x.user_id === id);
          if (!p) throw new ApiError(409, 'stale', 'La lista de miembros cambió. Recarga y vuelve a intentarlo.');
          return wrapDto(to, newRaw, id, await trustedKey(p));
        }),
    );
    const tokens = [];
    const revokedTokens = [];
    const revoked = [];
    for (const t of m.tokens) {
      const link = revokeTokens || (exclude && t.signer?.id === exclude) ? null : await linkToken(t, from, to, oldRaw, newRaw);
      if (link) tokens.push(link);
      else {
        revokedTokens.push(t.id);
        revoked.push(t.name);
      }
    }
    return {
      payload: { environment_id: env, key_version: to.keyVersion, secrets, wraps, recovery_wrap: await quorumWrap(to, newRaw), tokens, revoke_tokens: revokedTokens },
      exposed: [...exposed].sort(),
      revoked,
    };
  } finally {
    oldRaw.fill(0);
    newRaw.fill(0);
  }
}

// ------------------------------------------------------------------- Miembros

/** Entornos a los que la persona tiene derecho pero cuya clave aún no recibió. */
export const pendingEnvs = (m: Member, envs: Environment[]): Environment[] =>
  envs.filter((e) => (m.role === 'admin' || m.env_access.some((g) => g.environment_id === e.id)) && !m.keys.includes(e.id));

/** Envuelve las claves pendientes de una persona ya comprobada. */
export async function approveMember(org: string, project: string, m: Member, envs: Environment[], verified: boolean): Promise<void> {
  if ((await checkPerson(m)) !== 'verified') await pinPeople([asSigner(m)], verified);
  const wraps = await Promise.all(
    envs.map((e) =>
      withRawKey(org, project, e.id, async (raw, ref) => ({ ...(await wrapDto(ref, raw, m.user_id, fromBase64(m.enc_public_key))), key_version: ref.keyVersion })),
    ),
  );
  await api('POST', `/orgs/${org}/projects/${project}/wraps`, { wraps });
}

// -------------------------------------------------------------- Service Tokens

export interface TokenDraft {
  name: string;
  environment_id: string;
  can_write: boolean;
  expires_in_days: number;
  ip_allowlist: string[];
}

export const createServiceToken = (org: string, project: string, d: TokenDraft): Promise<string> =>
  withRawKey(org, project, d.environment_id, async (raw, ref) => {
    const t = await createToken(requireIdentity(), raw, ref);
    await api('POST', `/orgs/${org}/projects/${project}/tokens`, {
      ...d, public_id: t.publicId, auth_hash: toBase64(t.authHash), wrapped_key: toBase64(t.wrappedKey), key_version: ref.keyVersion,
      enc_public_key: toBase64(t.publicKey), key_signature: toBase64(t.signature),
    });
    return t.token;
  });

// --------------------------------------------------------------------- Quórum

export const quorumWrapsFor = (org: string, id: string, publicKey: Bytes, envs: { project_id: string; environment_id: string }[]) =>
  Promise.all(
    envs.map((e) =>
      withRawKey(org, e.project_id, e.environment_id, async (raw, ref) => {
        const w = await wrapForQuorum(publicKey, raw, ref, id);
        return { recovery_id: id, project_id: e.project_id, environment_id: e.environment_id, key_version: ref.keyVersion, ephemeral_key: toBase64(w.ephemeralKey), ciphertext: toBase64(w.ciphertext) };
      }),
    ),
  );

export async function approveQuorumRequest(org: string, request: Quorum['requests'][number]): Promise<void> {
  const user = await me();
  const enc = await trustedKey(request);
  const s = await api<{ recovery_id: string; ephemeral_key: B64; ciphertext: B64 }>('GET', `/orgs/${org}/recovery/share`);
  const e = await releaseShare(requireIdentity(), { ephemeralKey: fromBase64(s.ephemeral_key), ciphertext: fromBase64(s.ciphertext) }, org, s.recovery_id, user.id, request.id, {
    id: request.user_id,
    enc,
  });
  await api('POST', `/orgs/${org}/recovery/requests/${request.id}/approve`, { ephemeral_key: toBase64(e.ephemeralKey), ciphertext: toBase64(e.ciphertext) });
}

export const wrapForSelf = async (ref: EnvRef, raw: Bytes) => ({
  ...(await wrapDto(ref, raw, (await me()).id, requireIdentity().public.enc)),
  project_id: ref.project,
  key_version: ref.keyVersion,
});
