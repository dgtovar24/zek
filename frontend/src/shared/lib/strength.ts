/** Medidor de contraseñas. Sus diccionarios pesan, así que se cargan al usarlo. */

export interface Strength {
  /** De 0 (trivial) a 4 (muy fuerte). */
  score: number;
  hint: string;
}

export const minLength = 12;
export const minScore = 3;

const load = async () => {
  const [{ ZxcvbnFactory }, common, es] = await Promise.all([
    import('@zxcvbn-ts/core'),
    import('@zxcvbn-ts/language-common'),
    import('@zxcvbn-ts/language-es-es'),
  ]);
  return new ZxcvbnFactory({
    translations: es.translations,
    graphs: common.adjacencyGraphs,
    dictionary: { ...common.dictionary, ...es.dictionary },
    useLevenshteinDistance: true,
  });
};
let factory: ReturnType<typeof load> | undefined;

export async function strengthOf(password: string, related: string[]): Promise<Strength> {
  factory ??= load();
  const words = related.flatMap((r) => [r, ...r.split(/[\s@._-]+/)]).filter((w) => w.length > 2);
  const r = (await factory).check(password.slice(0, 128), ['zek', ...words]);
  return { score: r.score, hint: r.feedback.warning ?? r.feedback.suggestions[0] ?? '' };
}

export const labels = ['Muy débil', 'Débil', 'Mejorable', 'Fuerte', 'Muy fuerte'] as const;
