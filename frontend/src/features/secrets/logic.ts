import type { Changes, Secret } from '../../api/vault';
import type { SecretData } from '../../crypto';

export type Incoming = Pick<SecretData, 'key' | 'value'> & Partial<Pick<SecretData, 'tags' | 'comment'>>;
export type Policy = 'overwrite' | 'skip';

export interface Plan {
  create: SecretData[];
  update: { id: string; version: number; data: SecretData }[];
  /** Ya existen con otro contenido y la política es respetarlos. */
  skipped: string[];
  unchanged: string[];
}

const same = (a: SecretData, b: SecretData) => a.key === b.key && a.value === b.value && a.comment === b.comment && a.tags.join('\n') === b.tags.join('\n');

/** Versión nueva de un secreto concreto, o nada si no cambia. */
export const edit = (now: Secret, data: SecretData): Changes => (same(now, data) ? {} : { update: [{ id: now.id, version: now.version, data }] });

/** Decide qué crear y qué actualizar. Lo que no se indica se conserva. */
export function plan(existing: Secret[], incoming: Incoming[], policy: Policy = 'overwrite'): Plan {
  const byKey = new Map(existing.map((s) => [s.key, s]));
  const out: Plan = { create: [], update: [], skipped: [], unchanged: [] };
  for (const next of incoming) {
    const now = byKey.get(next.key);
    const data: SecretData = { key: next.key, value: next.value, tags: next.tags ?? now?.tags ?? [], comment: next.comment ?? now?.comment ?? '' };
    if (!now) out.create.push(data);
    else if (same(now, data)) out.unchanged.push(next.key);
    else if (policy === 'skip') out.skipped.push(next.key);
    else out.update.push({ id: now.id, version: now.version, data });
  }
  return out;
}

export const size = (c: Changes): number => (c.create?.length ?? 0) + (c.update?.length ?? 0) + (c.remove?.length ?? 0);

export const tagsOf = (secrets: Secret[]): string[] => [...new Set(secrets.flatMap((s) => s.tags))].sort((a, b) => a.localeCompare(b, 'es'));

/** Nombre nuevo: mayúsculas y guiones bajos. */
export const strictName = /^[A-Z_][A-Z0-9_]*$/;
export const toName = (s: string): string => s.toUpperCase().replace(/[\s-]/g, '_');
