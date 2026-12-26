import { api, ApiError, setUnauthorizedHandler } from '../../api/client';
import { loadMe } from '../../api/hooks';
import { endSession, queryClient } from '../../api/query';
import type { B64, Me, Passkey } from '../../api/types';
import {
  type Bytes, defaultKdf, derivePassword, equal, formatRecoveryKey, fromBase64, type Identity, importIdentity, IntegrityError, type KdfParams, newPrivateKeys,
  newRecoveryKey, openPrivateKeys, parseRecoveryKey, passkeyKey, random, recoveryKek, sealPrivateKeys, signIdentity, signRecovery, toBase64, toBase64Url,
} from '../../crypto';
import { type CreateOptions, createPasskey, type GetOptions, getPasskey } from '../../shared/lib/webauthn';
import type { Kit } from '../../shared/lib/recoveryKit';
import { useUi } from '../../stores/ui';
import { useVault } from '../../stores/vault';

/** El nombre de usuario entra en el AAD, así que debe coincidir byte a byte. */
export const normalizeUsername = (u: string): string => u.trim().toLowerCase();
export const usernamePattern = /^[a-z0-9][a-z0-9._@+-]{2,127}$/;

function currentUser(): Me {
  const user = queryClient.getQueryData<Me | null>(['me']);
  if (!user) throw new ApiError(401, 'unauthorized', 'Inicia sesión para continuar.');
  return user;
}

async function refreshMe(): Promise<Me> {
  const user = await loadMe();
  queryClient.setQueryData(['me'], user);
  return user ?? currentUser();
}

/** Abre la bóveda si las claves privadas corresponden a las públicas de la cuenta. */
async function openVault(raw: Bytes, user: Me): Promise<void> {
  const identity = await importIdentity(raw).finally(() => raw.fill(0));
  const same = equal(identity.public.enc, fromBase64(user.enc_public_key)) && equal(identity.public.sign, fromBase64(user.sign_public_key));
  if (!same) throw new IntegrityError('Las claves públicas de tu cuenta no son las tuyas. Puede que alguien haya manipulado el servidor.');
  useVault.getState().unlock(identity);
}

async function openWith(masterKey: CryptoKey, user: Me): Promise<Bytes> {
  try {
    return await openPrivateKeys(masterKey, fromBase64(user.wrapped_keys), user.username, 'zek-v1-user-keys');
  } catch {
    throw new Error('La contraseña maestra no es correcta.');
  }
}

// ------------------------------------------------------------------ Entrar

export interface MfaStep {
  ticket: string;
  methods: ('totp' | 'passkey')[];
  masterKey: CryptoKey;
}

/** Devuelve el paso siguiente si la cuenta tiene segundo factor. */
export async function signIn(name: string, password: string): Promise<MfaStep | null> {
  const username = normalizeUsername(name);
  const pre = await api<{ client_salt: B64; kdf: KdfParams }>('POST', '/auth/prelogin', { username });
  const { masterKey, authSecret } = await derivePassword(password, fromBase64(pre.client_salt), pre.kdf);
  const r = await api<{ mfa_required?: true; ticket: string; methods: MfaStep['methods'] }>('POST', '/auth/login', { username, auth_secret: toBase64(authSecret) });
  if (r.mfa_required) return { ticket: r.ticket, methods: r.methods, masterKey };
  await enter(masterKey);
  return null;
}

async function enter(masterKey: CryptoKey): Promise<void> {
  const user = await refreshMe();
  await openVault(await openWith(masterKey, user), user);
}

export async function verifyCode(step: MfaStep, code: string): Promise<void> {
  await api('POST', '/auth/mfa/totp', { ticket: step.ticket, code });
  await enter(step.masterKey);
}

export async function verifyPasskey(step: MfaStep): Promise<void> {
  const { id, options } = await api<{ id: string; options: GetOptions }>('POST', '/auth/mfa/passkey/begin', { ticket: step.ticket });
  const { response } = await getPasskey(options);
  await api('POST', '/auth/mfa/passkey/finish', { id, ticket: step.ticket, response });
  await enter(step.masterKey);
}

/** Entra solo con la passkey. Si esta no puede abrir la bóveda, queda bloqueada. */
export async function signInWithPasskey(): Promise<void> {
  const { id, options } = await api<{ id: string; options: GetOptions }>('POST', '/auth/passkey/begin');
  const { response, prf } = await getPasskey(options);
  const { prf_keys } = await api<{ prf_keys: B64 | null }>('POST', '/auth/passkey/finish', { id, response });
  const user = await refreshMe();
  if (prf && prf_keys) await openWithPrf(prf, prf_keys, user);
}

async function openWithPrf(prf: Bytes, keys: B64, user: Me): Promise<void> {
  const k = await passkeyKey(prf).finally(() => prf.fill(0));
  await openVault(await openPrivateKeys(k, fromBase64(keys), user.username, 'zek-v1-passkey-keys'), user);
}

export async function unlock(password: string): Promise<void> {
  const { masterKey } = await deriveOwn(password);
  await openVault(await openWith(masterKey, currentUser()), currentUser());
}

/** Desbloqueo local: el servidor no interviene, basta con la salida PRF. */
export async function unlockWithPasskey(passkeys: Passkey[]): Promise<void> {
  const { credentialId, prf } = await getPasskey({
    challenge: toBase64Url(random(32)),
    allowCredentials: passkeys.map((p) => ({ id: toBase64Url(fromBase64(p.credential_id)), type: 'public-key' })),
    userVerification: 'required',
  });
  const used = passkeys.find((p) => toBase64Url(fromBase64(p.credential_id)) === credentialId);
  if (!prf || !used?.prf_keys) throw new Error('Esta passkey no puede abrir la bóveda. Usa tu contraseña maestra.');
  await openWithPrf(prf, used.prf_keys, currentUser());
}

export async function signOut(): Promise<void> {
  // Cargar de nuevo la página vacía toda la memoria de la pestaña. Con una
  // invitación a medias no, porque también vive en ella.
  const reload = !useUi.getState().invite;
  // Otra petición a medias puede volver con un 401 y llevar a /login antes que
  // la recarga, que borraría lo que ya se hubiera escrito allí.
  if (reload) setUnauthorizedHandler(() => undefined);
  try {
    await api('POST', '/auth/logout');
  } catch (e) {
    if (!(e instanceof ApiError) || e.status !== 401) {
      setUnauthorizedHandler(endSession);
      throw e;
    }
  }
  if (reload) location.replace('/login');
  else endSession();
}

// ------------------------------------------------------------ Cuenta nueva

interface NewSecrets {
  body: { client_salt: B64; kdf: KdfParams; auth_secret: B64; wrapped_keys: B64 };
  authSecret: Bytes;
  salt: Bytes;
  wrapped: Bytes;
}

async function newCredentials(raw: Bytes, username: string, password: string): Promise<NewSecrets> {
  const salt = random(32);
  const { masterKey, authSecret } = await derivePassword(password, salt, defaultKdf);
  const wrapped = await sealPrivateKeys(masterKey, raw, username, 'zek-v1-user-keys');
  return { salt, authSecret, wrapped, body: { client_salt: toBase64(salt), kdf: defaultKdf, auth_secret: toBase64(authSecret), wrapped_keys: toBase64(wrapped) } };
}

async function newKit(raw: Bytes, username: string): Promise<{ kit: Kit; sealed: Bytes }> {
  const key = newRecoveryKey();
  const sealed = await sealPrivateKeys(await recoveryKek(key), raw, username, 'zek-v1-recovery-keys');
  const kit = { username, key: await formatRecoveryKey(key), createdAt: new Date() };
  key.fill(0);
  return { kit, sealed };
}

export interface NewAccount {
  kit: Kit;
  identity: Identity;
}

/** Genera la identidad en este navegador y la registra. */
export async function createAccount(name: string, displayName: string, password: string, send: (user: unknown) => Promise<unknown>): Promise<NewAccount> {
  const username = normalizeUsername(name);
  const raw = newPrivateKeys();
  try {
    const identity = await importIdentity(raw);
    const [cred, { kit, sealed }, signature] = await Promise.all([newCredentials(raw, username, password), newKit(raw, username), signIdentity(identity, username)]);
    await send({
      ...cred.body,
      username,
      display_name: displayName.trim(),
      enc_public_key: toBase64(identity.public.enc),
      sign_public_key: toBase64(identity.public.sign),
      identity_signature: toBase64(signature),
      recovery_keys: toBase64(sealed),
    });
    return { kit, identity };
  } finally {
    raw.fill(0);
  }
}

/** Termina el registro: a partir de aquí la bóveda está abierta. */
export async function enterNewAccount(account: NewAccount): Promise<void> {
  await refreshMe();
  useVault.getState().unlock(account.identity);
}

/** Restablece la contraseña con el Recovery Kit y devuelve el kit nuevo. */
export async function recover(name: string, keyText: string, password: string): Promise<Kit> {
  const username = normalizeUsername(name);
  const key = await parseRecoveryKey(keyText);
  const begin = await api<{ id: string; challenge: B64; recovery_keys: B64 }>('POST', '/auth/recover/begin', { username });
  const kek = await recoveryKek(key).finally(() => key.fill(0));
  const raw = await openPrivateKeys(kek, fromBase64(begin.recovery_keys), username, 'zek-v1-recovery-keys').catch(() => {
    throw new Error('La clave de recuperación no corresponde a ese usuario, o ya la sustituiste por otra.');
  });
  try {
    const identity = await importIdentity(raw);
    const [cred, { kit, sealed }] = await Promise.all([newCredentials(raw, username, password), newKit(raw, username)]);
    const signature = await signRecovery(identity, fromBase64(begin.challenge), cred.salt, cred.authSecret, cred.wrapped, sealed);
    await api('POST', '/auth/recover/finish', { ...cred.body, id: begin.id, recovery_keys: toBase64(sealed), signature: toBase64(signature) });
    return kit;
  } finally {
    raw.fill(0);
  }
}

// ----------------------------------------------- Acciones con la contraseña

export interface OwnKeys {
  masterKey: CryptoKey;
  /** Prueba para el servidor de que se conoce la contraseña. */
  authSecret: B64;
}

export async function deriveOwn(password: string): Promise<OwnKeys> {
  const user = currentUser();
  const { masterKey, authSecret } = await derivePassword(password, fromBase64(user.client_salt), user.kdf);
  return { masterKey, authSecret: toBase64(authSecret) };
}

export async function changePassword(current: string, next: string): Promise<void> {
  const user = currentUser();
  const own = await deriveOwn(current);
  const raw = await openWith(own.masterKey, user);
  try {
    const cred = await newCredentials(raw, user.username, next);
    await api('POST', '/me/password', { ...cred.body, current_auth_secret: own.authSecret });
  } finally {
    raw.fill(0);
  }
  await refreshMe();
}

export async function regenerateKit(own: OwnKeys): Promise<Kit> {
  const user = currentUser();
  const raw = await openWith(own.masterKey, user);
  try {
    const { kit, sealed } = await newKit(raw, user.username);
    await api('POST', '/me/recovery', { auth_secret: own.authSecret, recovery_keys: toBase64(sealed) });
    await refreshMe();
    return kit;
  } finally {
    raw.fill(0);
  }
}

/**
 * Registra una passkey. Si el autenticador admite PRF, además guarda una copia
 * de las claves privadas que solo esa passkey puede abrir. Devuelve si pudo.
 */
export async function addPasskey(own: OwnKeys, name: string): Promise<boolean> {
  const user = currentUser();
  const { id, options } = await api<{ id: string; options: CreateOptions }>('POST', '/me/passkeys/begin', { auth_secret: own.authSecret });
  const created = await createPasskey(options);
  const saved = await api<{ id: string }>('POST', '/me/passkeys/finish', { id, name, response: created.response });
  let { prf } = created;
  // Muchos autenticadores solo entregan la salida PRF al verificarse, no al crearse.
  prf ??= await getPasskey({ challenge: toBase64Url(random(32)), allowCredentials: [{ id: created.credentialId, type: 'public-key' }], userVerification: 'required' }).then(
    (a) => a.prf,
    () => null,
  );
  if (prf) {
    const raw = await openWith(own.masterKey, user);
    try {
      const sealed = await sealPrivateKeys(await passkeyKey(prf), raw, user.username, 'zek-v1-passkey-keys');
      await api('PUT', `/me/passkeys/${saved.id}/keys`, { prf_keys: toBase64(sealed) });
    } finally {
      raw.fill(0);
      prf.fill(0);
    }
  }
  await refreshMe();
  return prf !== null;
}
