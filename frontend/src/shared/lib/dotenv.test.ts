import { describe, expect, it } from 'vitest';
import vectors from '../../../../docs/dotenv-vectors.json';
import { formatEnv, parseEnv } from './dotenv';

// La CLI pasa los mismos casos en cli/internal/dotenv.
describe('dotenv', () => {
  it.each(vectors.parse)('lee $text', ({ text, entries, invalid }) => {
    expect(parseEnv(text)).toEqual({ entries: entries.map(([key, value]) => ({ key, value })), invalid });
  });

  it('va y vuelve sin perder nada', () => {
    const entries = vectors.roundtrip.map((value, i) => ({ key: `K${i}`, value }));
    expect(parseEnv(formatEnv(entries))).toEqual({ entries, invalid: [] });
  });
});
