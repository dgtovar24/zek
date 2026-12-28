/**
 * Referencias entre secretos: ${{NOMBRE}} se cambia por el valor de ese otro
 * secreto del mismo entorno. $${{NOMBRE}} es el texto literal ${{NOMBRE}}.
 * Espejo de cli/internal/refs: los dos pasan los casos de docs/ref-vectors.json.
 */
const pattern = /(\$?)\$\{\{[ \t]*([A-Za-z_][A-Za-z0-9_]*)[ \t]*\}\}/g;
const maxSize = 1 << 20;

/** Por qué no se puede resolver un secreto. Nunca lleva valores. */
export class RefError extends Error {
  constructor(readonly kind: 'unknown' | 'cycle' | 'size', readonly key: string, readonly ref: string) {
    super(
      kind === 'unknown' ? `«${key}» usa «${ref}», que no existe en este entorno.`
      : kind === 'cycle' ? `«${key}» y «${ref}» se usan entre sí: la referencia no termina nunca.`
      : `«${key}» supera 1 MB al resolver sus referencias.`,
    );
    this.name = 'RefError';
  }
}

export type Resolve = (key: string) => string;

/** Devuelve una función que da cada valor con sus referencias resueltas, o lanza RefError. */
export function resolver(secrets: { key: string; value: string }[]): Resolve {
  const raw = new Map(secrets.map((s) => [s.key, s.value]));
  const done = new Map<string, string>();
  const open = new Set<string>();
  const get = (key: string): string => {
    const known = done.get(key);
    if (known !== undefined) return known;
    open.add(key);
    try {
      let size = 0;
      const out = (raw.get(key) ?? '').replace(pattern, (all: string, escaped: string, ref: string) => {
        if (escaped) return all.slice(1);
        if (!raw.has(ref)) throw new RefError('unknown', key, ref);
        if (open.has(ref)) throw new RefError('cycle', key, ref);
        const v = get(ref);
        size += v.length;
        if (size > maxSize) throw new RefError('size', key, ref);
        return v;
      });
      done.set(key, out);
      return out;
    } finally {
      open.delete(key);
    }
  };
  return get;
}
