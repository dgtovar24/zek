import { describe, expect, it } from 'vitest';
import type { Secret } from '../../api/vault';
import { plan, strictName, toName } from './logic';

const secret = (key: string, value: string, extra: Partial<Secret> = {}): Secret => ({
  id: key, key, value, tags: ['db'], comment: 'nota', version: 3, author: 'ana', authorType: 'user', createdAt: '', updatedAt: '', ...extra,
});

describe('plan', () => {
  const now = [secret('A', '1'), secret('B', '2')];

  it('crea lo nuevo y actualiza lo distinto sin perder etiquetas ni comentario', () => {
    const p = plan(now, [{ key: 'A', value: '9' }, { key: 'C', value: '3' }]);
    expect(p.update).toEqual([{ id: 'A', version: 3, data: { key: 'A', value: '9', tags: ['db'], comment: 'nota' } }]);
    expect(p.create).toEqual([{ key: 'C', value: '3', tags: [], comment: '' }]);
  });

  it('no genera versiones nuevas de lo que no cambia', () => {
    expect(plan(now, [{ key: 'A', value: '1' }])).toMatchObject({ create: [], update: [], unchanged: ['A'] });
  });

  it('respeta los existentes si se pide', () => {
    expect(plan(now, [{ key: 'B', value: 'x' }, { key: 'D', value: '4' }], 'skip')).toMatchObject({ skipped: ['B'], update: [], create: [{ key: 'D' }] });
  });
});

it('propone nombres válidos', () => {
  expect(toName('stripe secret-key')).toBe('STRIPE_SECRET_KEY');
  expect(strictName.test('1A')).toBe(false);
});
