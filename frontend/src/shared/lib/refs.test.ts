import { expect, it } from 'vitest';
import vectors from '../../../../docs/ref-vectors.json';
import { RefError, resolver } from './refs';

// La CLI pasa los mismos casos en cli/internal/refs.
it.each(vectors.cases)('resuelve $values', ({ values, resolved, errors }) => {
  const get = resolver(Object.entries(values as Record<string, string | undefined>).map(([key, value]) => ({ key, value: value ?? '' })));
  for (const key of Object.keys(values)) {
    const bad = (errors as Record<string, unknown>)[key];
    let out: unknown;
    try {
      out = get(key);
    } catch (e) {
      out = e instanceof RefError && [e.kind, e.key, e.ref];
    }
    expect(out).toEqual(bad ?? (resolved as Record<string, unknown>)[key]);
  }
});

it('una cadena que se duplica en cada paso no agota la memoria', () => {
  const chain = Array.from({ length: 40 }, (_, i) => ({ key: `A${i + 1}`, value: `\${{A${i}}}\${{A${i}}}` }));
  expect(() => resolver([{ key: 'A0', value: 'x'.repeat(1024) }, ...chain])('A40')).toThrow('supera');
});
