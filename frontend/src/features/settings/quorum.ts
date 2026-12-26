import { v7 as uuidv7 } from 'uuid';
import { api } from '../../api/client';
import { queryClient } from '../../api/query';
import type { B64, Me, Person, Quorum } from '../../api/types';
import { checkQuorum, getQuorum, quorumWrapsFor, trustedKey, wrapForSelf } from '../../api/vault';
import { createQuorum, fromBase64, IntegrityError, recoverEnvKeys, toBase64 } from '../../crypto';
import { requireIdentity } from '../../stores/vault';

/** Añade la copia de recuperación de los entornos cuya clave tengo. */
export async function coverQuorum(org: string): Promise<number> {
  await queryClient.invalidateQueries({ queryKey: ['quorum', org] });
  const q = await getQuorum(org);
  if (!q.enabled || q.uncovered.length === 0) return 0;
  const wraps = await quorumWrapsFor(org, q.id, await checkQuorum(org, q), q.uncovered);
  await api('POST', `/orgs/${org}/recovery/wraps`, { wraps });
  await queryClient.invalidateQueries({ queryKey: ['quorum', org] });
  return wraps.length;
}

/** Genera la clave de recuperación, la reparte y la olvida. */
export async function startQuorum(org: string, custodians: Person[], threshold: number): Promise<number> {
  const people: { id: string; enc: Awaited<ReturnType<typeof trustedKey>> }[] = [];
  // De una en una: cada huella nueva abre su propia pregunta.
  for (const c of custodians) people.push({ id: c.user_id, enc: await trustedKey(c) });
  const id = uuidv7();
  const q = await createQuorum(requireIdentity(), org, id, threshold, people);
  await api('POST', `/orgs/${org}/recovery`, {
    id, threshold, public_key: toBase64(q.publicKey), signature: toBase64(q.signature), wraps: [],
    shares: q.shares.map((s) => ({ custodian_id: s.custodian, ephemeral_key: toBase64(s.ephemeralKey), ciphertext: toBase64(s.ciphertext) })),
  });
  return coverQuorum(org);
}

interface Sealed {
  ephemeral_key: B64;
  ciphertext: B64;
}
const envelope = (e: Sealed) => ({ ephemeralKey: fromBase64(e.ephemeral_key), ciphertext: fromBase64(e.ciphertext) });

/** Reúne los fragmentos, abre las claves de entorno y las envuelve para mí. */
export async function finishQuorum(org: string, me: Me, q: Quorum, request: string): Promise<number> {
  const publicKey = await checkQuorum(org, q);
  const m = await api<{ shares: Sealed[]; wraps: (Sealed & { project_id: string; environment_id: string; key_version: number })[] }>('GET', `/orgs/${org}/recovery/requests/${request}/material`);
  const sealed = m.wraps.map((w) => ({ ...envelope(w), ref: { org, project: w.project_id, env: w.environment_id, keyVersion: w.key_version } }));
  const keys = await recoverEnvKeys(requireIdentity(), me.id, org, q.id, request, publicKey, m.shares.map(envelope), sealed);
  try {
    const wraps = await Promise.all(
      keys.map((raw, i) => {
        const from = sealed[i];
        if (!from) throw new IntegrityError();
        return wrapForSelf(from.ref, raw);
      }),
    );
    await api('POST', `/orgs/${org}/recovery/requests/${request}/complete`, { wraps });
    return wraps.length;
  } finally {
    for (const k of keys) k.fill(0);
    await queryClient.invalidateQueries();
  }
}
