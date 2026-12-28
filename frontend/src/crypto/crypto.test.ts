import { describe, expect, it } from 'vitest';
import vectors from '../../../docs/crypto-vectors/v1.json';
import {
  type Bytes, createQuorum, createToken, defaultKdf, derivePassword, deriveKey, type EnvRef, fingerprint, formatRecoveryKey, importAes, importIdentity,
  IntegrityError, newEnvKey, newPrivateKeys, newRecoveryKey, openNote, openPersonal, openPrivateKeys, openSecret, openTokenKey, openTokenLink, parseRecoveryKey, random, recoverEnvKeys,
  recoveryKek, releaseShare, sealNote, sealPersonal, sealPrivateKeys, sealSecret, sealTokenLink, sha256, signIdentity, signPin, toHex, unwrapEnvKey, utf8, verifyIdentity, verifyPin, verifyQuorum, verifyTokenKey,
  wrapEnvKey, wrapForQuorum,
} from '.';
import { context, u32, uuidBytes } from './bytes';
import { seal } from './primitives';

const hex = (s: string): Bytes => Uint8Array.from(s.match(/../g) ?? [], (x) => parseInt(x, 16));
const uuid = () => crypto.randomUUID();
const ref = (): EnvRef => ({ org: uuid(), project: uuid(), env: uuid(), keyVersion: 1 });
const person = async () => ({ id: uuid(), identity: await importIdentity(newPrivateKeys()) });

const v = vectors;
const vRef: EnvRef = { org: v.env_wrap.org_id, project: v.env_wrap.project_id, env: v.env_wrap.environment_id, keyVersion: v.env_wrap.key_version };

describe('vectores compartidos con la CLI', () => {
  it.each(v.password)('Argon2id y HKDF: $password', async (p) => {
    const k = await derivePassword(p.password, hex(p.salt), p.kdf);
    expect(toHex(k.authSecret)).toBe(p.auth_secret);
    // La MasterKey no es extraíble: se compara lo que cifra.
    const [n, aad] = [new Uint8Array(12), utf8('x')];
    expect(toHex(await seal(k.masterKey, aad, aad, n))).toBe(toHex(await seal(await importAes(hex(p.master_key)), aad, aad, n)));
    expect(k.masterKey.extractable).toBe(false);
  });

  it('identidad, huella y Recovery Kit', async () => {
    const i = v.identity;
    const id = await importIdentity(hex(i.private));
    expect(toHex(id.public.enc)).toBe(i.enc_public);
    expect(toHex(id.public.sign)).toBe(i.sign_public);
    expect(toHex(await signIdentity(id, i.username))).toBe(i.identity_signature);
    expect(await fingerprint(id.public, i.username)).toBe(i.fingerprint);
    const mk = await importAes(hex(i.master_key));
    expect(toHex(await openPrivateKeys(mk, hex(i.wrapped_keys), i.username, 'zek-v1-user-keys'))).toBe(i.private);
    expect(await formatRecoveryKey(hex(i.recovery_key))).toBe(i.recovery_formatted);
    const kek = await recoveryKek(await parseRecoveryKey(i.recovery_formatted));
    expect(toHex(await openPrivateKeys(kek, hex(i.recovery_keys), i.username, 'zek-v1-recovery-keys'))).toBe(i.private);
    expect(toHex(await signPin(id, v.env_wrap.user_id, v.pin.subject_id, id.public, v.pin.verified))).toBe(v.pin.signature);
    expect(await verifyPin(id.public, v.env_wrap.user_id, v.pin.subject_id, id.public, !v.pin.verified, hex(v.pin.signature))).toBe(false);
  });

  it('clave de entorno, secreto y Service Token', async () => {
    const id = await importIdentity(hex(v.identity.private));
    const w = { ephemeralKey: hex(v.env_wrap.ephemeral_key), ciphertext: hex(v.env_wrap.ciphertext) };
    const raw = await unwrapEnvKey(id, w, hex(v.env_wrap.signature), id.public.sign, vRef, v.env_wrap.user_id);
    expect(toHex(raw)).toBe(v.env_wrap.environment_key);
    const key = await importAes(raw);
    expect(await openSecret(key, hex(v.secret.ciphertext), vRef, v.secret.id, v.secret.version)).toEqual({ ...(JSON.parse(v.secret.plaintext) as object), renew_at: '' });
    const aad = context('zek-v1-secret', ...[vRef.org, vRef.project, vRef.env, v.secret.id].map(uuidBytes), u32(v.secret.version), u32(vRef.keyVersion));
    expect(toHex(await seal(key, utf8(v.secret.plaintext), aad, hex(v.secret.nonce)))).toBe(v.secret.ciphertext);
    expect(toHex(await openTokenKey(v.service_token.token, hex(v.service_token.wrapped_key), vRef))).toBe(v.env_wrap.environment_key);

    const t = v.service_token;
    expect(await verifyTokenKey(id.public.sign, vRef, hex(t.enc_public_key), t.token.slice(7, 39), hex(t.key_signature))).toBe(true);
    const link = { ephemeralKey: hex(t.link_ephemeral_key), ciphertext: hex(t.link_ciphertext) };
    expect(toHex(await openTokenLink(t.token, link, raw, { ...vRef, keyVersion: vRef.keyVersion + 1 }))).toBe(t.next_environment_key);
    const p = v.personal;
    const mine = await openPersonal(id, { ephemeralKey: hex(p.ephemeral_key), ciphertext: hex(p.ciphertext) }, hex(p.signature), vRef, v.env_wrap.user_id, p.version);
    expect({ values: mine }).toEqual(JSON.parse(p.plaintext));
    expect(await openNote(key, vRef, v.change_note.change_id, hex(v.change_note.ciphertext))).toBe(v.change_note.plaintext);
  });
});

describe('servidor malicioso', () => {
  it('no puede mover ni rebobinar un secreto', async () => {
    const [r, id, key] = [ref(), uuid(), await importAes(newEnvKey())];
    const ct = await sealSecret(key, r, id, 5, { key: 'A', value: 'b', tags: [], comment: '', renew_at: '' });
    await expect(openSecret(key, ct, r, id, 5)).resolves.toMatchObject({ value: 'b' });
    for (const [x, i, n] of [
      [{ ...r, org: uuid() }, id, 5], [{ ...r, project: uuid() }, id, 5], [{ ...r, env: uuid() }, id, 5],
      [{ ...r, keyVersion: 2 }, id, 5], [r, uuid(), 5], [r, id, 4],
    ] as [EnvRef, string, number][]) {
      await expect(openSecret(key, ct, x, i, n)).rejects.toThrow(IntegrityError);
    }
  });

  it('no puede entregar una clave de entorno firmada por otro', async () => {
    const [ana, bob, eve, r, raw] = [await person(), await person(), await person(), ref(), newEnvKey()];
    const w = await wrapEnvKey(ana.identity, raw, r, bob.id, bob.identity.public.enc);
    expect(toHex(await unwrapEnvKey(bob.identity, w, w.signature, ana.identity.public.sign, r, bob.id))).toBe(toHex(raw));
    await expect(unwrapEnvKey(bob.identity, w, w.signature, eve.identity.public.sign, r, bob.id)).rejects.toThrow(IntegrityError);
    await expect(unwrapEnvKey(eve.identity, w, w.signature, ana.identity.public.sign, r, bob.id)).rejects.toThrow(IntegrityError);
    await expect(wrapEnvKey(ana.identity, raw, r, bob.id, new Uint8Array(32))).rejects.toThrow();
  });

  it('no puede cambiar las claves públicas de una identidad', async () => {
    const [ana, eve] = [await person(), await person()];
    const sig = await signIdentity(ana.identity, 'ana');
    expect(await verifyIdentity(ana.identity.public, 'ana', sig)).toBe(true);
    expect(await verifyIdentity({ ...ana.identity.public, enc: eve.identity.public.enc }, 'ana', sig)).toBe(false);
    expect(await verifyIdentity(ana.identity.public, 'eva', sig)).toBe(false);
  });

  it('no puede rebajar Argon2id', async () => {
    await expect(derivePassword('x', random(32), { ...defaultKdf, memory_kib: 1024 })).rejects.toThrow('inseguros');
  });
});

it('las claves importadas no son extraíbles', async () => {
  const { identity } = await person();
  for (const k of [identity.encKey, identity.signKey, await importAes(newEnvKey()), await deriveKey(random(32), 'x')]) {
    expect(k.extractable).toBe(false);
  }
});

it('el Recovery Kit detecta erratas y se lee desde el archivo completo', async () => {
  const key = newRecoveryKey();
  const text = await formatRecoveryKey(key);
  expect(toHex(await parseRecoveryKey(`Zek\nUsuario: ana\n\n${text}\n\nGuárdalo.`))).toBe(toHex(key));
  expect(toHex(await parseRecoveryKey(text.toLowerCase().replaceAll('-', ' ')))).toBe(toHex(key));
  const at = 12;
  const typo = text.slice(0, at) + (text[at] === 'A' ? 'B' : 'A') + text.slice(at + 1);
  await expect(parseRecoveryKey(typo)).rejects.toThrow('no es válida');
  const { identity } = await person();
  expect(identity).toBeDefined();
  const raw = newPrivateKeys();
  const sealed = await sealPrivateKeys(await recoveryKek(key), raw, 'ana', 'zek-v1-recovery-keys');
  await expect(openPrivateKeys(await recoveryKek(key), sealed, 'eva', 'zek-v1-recovery-keys')).rejects.toThrow(IntegrityError);
});

it('el servidor recibe solo el hash del token', async () => {
  const r = ref();
  const raw = newEnvKey();
  const { identity } = await person();
  const t = await createToken(identity, raw, r);
  const [, auth = '', wrap = ''] = t.token.split('.');
  expect(toHex(t.authHash)).toBe(toHex(await sha256(utf8(auth))));
  expect(wrap).toHaveLength(43);
  expect(toHex(await openTokenKey(t.token, t.wrappedKey, r))).toBe(toHex(raw));
});

it('un token sigue abriendo tras rotar, pero solo con las dos claves', async () => {
  const [r, old, next] = [ref(), newEnvKey(), newEnvKey()];
  const { identity } = await person();
  const t = await createToken(identity, old, r);
  expect(await verifyTokenKey(identity.public.sign, r, t.publicKey, t.publicId, t.signature)).toBe(true);
  expect(await verifyTokenKey(identity.public.sign, r, random(32), t.publicId, t.signature)).toBe(false);
  const to = { ...r, keyVersion: 2 };
  const link = await sealTokenLink(t.publicKey, old, next, to, t.publicId);
  expect(toHex(await openTokenLink(t.token, link, old, to))).toBe(toHex(next));
  await expect(openTokenLink(t.token, link, newEnvKey(), to)).rejects.toThrow(IntegrityError);
  await expect(openTokenLink((await createToken(identity, old, r)).token, link, old, to)).rejects.toThrow(IntegrityError);
});

it('los valores personales solo valen firmados por su dueño y en su versión', async () => {
  const [ana, eve, r] = [await person(), await person(), ref()];
  const e = await sealPersonal(ana.identity, { A: 'mía' }, r, ana.id, 3);
  expect(await openPersonal(ana.identity, e, e.signature, r, ana.id, 3)).toEqual({ A: 'mía' });
  await expect(openPersonal(ana.identity, e, e.signature, r, ana.id, 2)).rejects.toThrow(IntegrityError);
  const forged = await sealPersonal({ ...eve.identity, public: { ...eve.identity.public, enc: ana.identity.public.enc } }, { A: 'suya' }, r, ana.id, 3);
  await expect(openPersonal(ana.identity, forged, forged.signature, r, ana.id, 3)).rejects.toThrow(IntegrityError);
  const key = await importAes(newEnvKey());
  await expect(openNote(key, r, uuid(), await sealNote(key, r, uuid(), 'x'))).rejects.toThrow(IntegrityError);
});

it('quórum: con el umbral se recupera, con menos no', async () => {
  const org = uuid();
  const [rec, req] = [uuid(), uuid()];
  const people = await Promise.all([person(), person(), person()]);
  const [ana, bob, cat] = people;
  const q = await createQuorum(ana.identity, org, rec, 2, people.map((p) => ({ id: p.id, enc: p.identity.public.enc })));
  expect(await verifyQuorum(ana.identity.public, org, rec, q.publicKey, 2, q.signature)).toBe(true);
  expect(await verifyQuorum(ana.identity.public, org, rec, random(32), 2, q.signature)).toBe(false);
  const r = { ...ref(), org };
  const raw = newEnvKey();
  const wrap = { ...(await wrapForQuorum(q.publicKey, raw, r, rec)), ref: r };
  const dan = await person();
  const release = (p: typeof ana) => {
    const share = q.shares.find((s) => s.custodian === p.id);
    if (!share) throw new Error('sin fragmento');
    return releaseShare(p.identity, share, org, rec, p.id, req, { id: dan.id, enc: dan.identity.public.enc });
  };
  const shares = [await release(bob), await release(cat)];
  const keys = await recoverEnvKeys(dan.identity, dan.id, org, rec, req, q.publicKey, shares, [wrap]);
  expect(keys.map(toHex)).toEqual([toHex(raw)]);
  await expect(recoverEnvKeys(dan.identity, dan.id, org, rec, req, q.publicKey, shares.slice(0, 1), [wrap])).rejects.toThrow();
  await expect(recoverEnvKeys(ana.identity, ana.id, org, rec, req, q.publicKey, shares, [wrap])).rejects.toThrow(IntegrityError);
});
