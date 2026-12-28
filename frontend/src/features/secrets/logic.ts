import type { Changes, Secret } from '../../api/vault';
import type { SecretData } from '../../crypto';
import { resolver } from '../../shared/lib/refs';

export type Incoming = Pick<SecretData, 'key' | 'value'> & Partial<Pick<SecretData, 'tags' | 'comment' | 'renew_at'>>;
export type Policy = 'overwrite' | 'skip';

export interface Plan {
  create: SecretData[];
  update: { id: string; version: number; data: SecretData }[];
  /** Ya existen con otro contenido y la política es respetarlos. */
  skipped: string[];
  unchanged: string[];
}

const same = (a: SecretData, b: SecretData) => a.key === b.key && a.value === b.value && a.comment === b.comment && a.renew_at === b.renew_at && a.tags.join('\n') === b.tags.join('\n');

/** Versión nueva de un secreto concreto, o nada si no cambia. */
export const edit = (now: Secret, data: SecretData): Changes => (same(now, data) ? {} : { update: [{ id: now.id, version: now.version, data }] });

/** Decide qué crear y qué actualizar. Lo que no se indica se conserva. */
export function plan(existing: Secret[], incoming: Incoming[], policy: Policy = 'overwrite'): Plan {
  const byKey = new Map(existing.map((s) => [s.key, s]));
  const out: Plan = { create: [], update: [], skipped: [], unchanged: [] };
  for (const next of incoming) {
    const now = byKey.get(next.key);
    const data: SecretData = { key: next.key, value: next.value, tags: next.tags ?? now?.tags ?? [], comment: next.comment ?? now?.comment ?? '', renew_at: next.renew_at ?? now?.renew_at ?? '' };
    if (!now) out.create.push(data);
    else if (same(now, data)) out.unchanged.push(next.key);
    else if (policy === 'skip') out.skipped.push(next.key);
    else out.update.push({ id: now.id, version: now.version, data });
  }
  return out;
}

/**
 * Un .env exportado trae las referencias ya resueltas. Si el valor es el mismo
 * resultado, se deja la referencia en vez de cambiarla por una copia.
 */
export function keepReferences(existing: Secret[], incoming: Incoming[]): Incoming[] {
  const value = resolver(existing);
  const byKey = new Map(existing.map((s) => [s.key, s]));
  return incoming.map((next) => {
    const now = byKey.get(next.key);
    try {
      return now && value(next.key) === next.value ? { ...next, value: now.value } : next;
    } catch {
      return next;
    }
  });
}

export const size = (c: Changes): number => (c.create?.length ?? 0) + (c.update?.length ?? 0) + (c.remove?.length ?? 0) + (c.restore?.length ?? 0);

export const tagsOf = (secrets: Secret[]): string[] => [...new Set(secrets.flatMap((s) => s.tags))].sort((a, b) => a.localeCompare(b, 'es'));

/** Nombre nuevo: mayúsculas y guiones bajos. */
export const strictName = /^[A-Z_][A-Z0-9_]*$/;
export const toName = (s: string): string => s.toUpperCase().replace(/[\s-]/g, '_');

export interface Row {
  key: string;
  a?: Secret;
  b?: Secret;
}

export interface Comparison {
  onlyA: Row[];
  onlyB: Row[];
  changed: Row[];
  same: Row[];
}

/** Compara lo que se guardó en dos entornos, sin resolver referencias. */
export function compare(a: Secret[], b: Secret[]): Comparison {
  const [inA, inB] = [new Map(a.map((s) => [s.key, s])), new Map(b.map((s) => [s.key, s]))];
  const out: Comparison = { onlyA: [], onlyB: [], changed: [], same: [] };
  for (const key of [...new Set([...inA.keys(), ...inB.keys()])].sort((x, y) => x.localeCompare(y))) {
    const [x, y] = [inA.get(key), inB.get(key)];
    if (x && y) out[x.value === y.value ? 'same' : 'changed'].push({ key, a: x, b: y });
    else if (x) out.onlyA.push({ key, a: x });
    else if (y) out.onlyB.push({ key, b: y });
  }
  return out;
}

/** Con cuántos días de antelación se avisa de una renovación. */
export const renewSoon = 14;

/** Días que faltan hasta una fecha AAAA-MM-DD, o null si no hay o no es válida. */
export function daysUntil(date: string, now = new Date()): number | null {
  const m = /^(\d{4})-(\d\d)-(\d\d)$/.exec(date);
  if (!m) return null;
  return Math.round((Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3])) - Date.UTC(now.getFullYear(), now.getMonth(), now.getDate())) / 86_400_000);
}

export const isDue = (s: Pick<SecretData, 'renew_at'>): boolean => {
  const days = daysUntil(s.renew_at);
  return days !== null && days <= renewSoon;
};
