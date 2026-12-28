import { describe, expect, it } from 'vitest';
import type { Secret } from '../../api/vault';
import { compare, daysUntil, keepReferences, plan, strictName, toName } from './logic';

const secret = (key: string, value: string, extra: Partial<Secret> = {}): Secret => ({
  id: key, key, value, tags: ['db'], comment: 'nota', renew_at: '2027-01-01', version: 3, author: 'ana', authorType: 'user', createdAt: '', updatedAt: '', ...extra,
});

describe('comparar entornos', () => {
  it('separa lo que falta, lo distinto y lo igual', () => {
    const d = compare([secret('A', '1'), secret('B', '2'), secret('C', '3')], [secret('B', 'x'), secret('C', '3'), secret('D', '4')]);
    expect([d.onlyA, d.onlyB, d.changed, d.same].map((l) => l.map((r) => r.key).join())).toEqual(['A', 'D', 'B', 'C']);
  });
});

it('calcula cuántos días faltan para renovar', () => {
  const now = new Date(2027, 0, 10, 23, 30);
  expect([daysUntil('2027-01-10', now), daysUntil('2027-01-09', now), daysUntil('2027-02-10', now), daysUntil('', now), daysUntil('2027-01', now)]).toEqual([0, -1, 31, null, null]);
});

it('importar lo exportado no cambia una referencia por su resultado', () => {
  const now = [secret('HOST', 'db'), secret('URL', 'postgres://${{HOST}}')];
  expect(keepReferences(now, [{ key: 'URL', value: 'postgres://db' }, { key: 'HOST', value: 'otro' }]).map((s) => s.value)).toEqual(['postgres://${{HOST}}', 'otro']);
});

describe('plan', () => {
  const now = [secret('A', '1'), secret('B', '2')];

  it('crea lo nuevo y actualiza lo distinto sin perder etiquetas ni comentario', () => {
    const p = plan(now, [{ key: 'A', value: '9' }, { key: 'C', value: '3' }]);
    expect(p.update).toEqual([{ id: 'A', version: 3, data: { key: 'A', value: '9', tags: ['db'], comment: 'nota', renew_at: '2027-01-01' } }]);
    expect(p.create).toEqual([{ key: 'C', value: '3', tags: [], comment: '', renew_at: '' }]);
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
