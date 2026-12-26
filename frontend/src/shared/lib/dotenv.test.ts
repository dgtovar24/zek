import { describe, expect, it } from 'vitest';
import { formatEnv, parseEnv } from './dotenv';

const values = (text: string) => Object.fromEntries(parseEnv(text).entries.map((e) => [e.key, e.value]));

describe('parseEnv', () => {
  it('entiende las formas habituales', () => {
    expect(
      values(`# comentario
export A=uno
B = dos   # al final
C="con \\"comillas\\" y\\nsalto"
D='literal \\n $HOME'
E=
F=https://x.test/#ancla
G=a#b
`),
    ).toEqual({ A: 'uno', B: 'dos', C: 'con "comillas" y\nsalto', D: 'literal \\n $HOME', E: '', F: 'https://x.test/#ancla', G: 'a#b' });
  });

  it('lee valores de varias líneas y sigue contando bien', () => {
    const r = parseEnv('K="-----BEGIN-----\nabc\n-----END-----"\n1MAL=x\nOK=1');
    expect(r.entries).toEqual([{ key: 'K', value: '-----BEGIN-----\nabc\n-----END-----' }, { key: 'OK', value: '1' }]);
    expect(r.invalid).toEqual([4]);
  });

  it('señala lo que no entiende en vez de callarlo', () => {
    expect(parseEnv('sin igual\nA="abierta\nB=2').invalid).toEqual([1, 2]);
    expect(values('A="abierta\nB=2')).toEqual({ B: '2' });
  });

  it('se queda con la última aparición, como un shell', () => {
    expect(values('A=1\r\nA=2\r\n')).toEqual({ A: '2' });
  });
});

describe('formatEnv', () => {
  it('va y vuelve sin perder nada', () => {
    const entries = ['', 'simple', 'con espacios', "it's", '"dobles"', '$HOME `x` \\n', 'l1\nl2\r\n', ' bordes ', '#no', 'ñ€', "mezcla ' \" $ \\ `"].map((value, i) => ({ key: `K${i}`, value }));
    expect(parseEnv(formatEnv(entries))).toEqual({ entries, invalid: [] });
  });
});
