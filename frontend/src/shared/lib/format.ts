const relative = new Intl.RelativeTimeFormat('es', { numeric: 'auto' });
const steps: [Intl.RelativeTimeFormatUnit, number][] = [
  ['year', 31_536_000],
  ['month', 2_592_000],
  ['week', 604_800],
  ['day', 86_400],
  ['hour', 3600],
  ['minute', 60],
];

export function ago(iso: string, now = Date.now()): string {
  const s = (new Date(iso).getTime() - now) / 1000;
  for (const [unit, size] of steps) if (Math.abs(s) >= size) return relative.format(Math.round(s / size), unit);
  return 'ahora mismo';
}

export const dateTime = (iso: string): string => new Date(iso).toLocaleString('es', { dateStyle: 'medium', timeStyle: 'short' });
export const exactTime = (iso: string): string => new Date(iso).toLocaleString('es', { dateStyle: 'short', timeStyle: 'medium' });
export const day = (iso: string): string => new Date(iso).toLocaleDateString('es', { dateStyle: 'medium' });

export const plural = (n: number, one: string, many = `${one}s`): string => `${n.toLocaleString('es')} ${n === 1 ? one : many}`;

/** «Firefox en Linux» a partir del User-Agent. */
export function device(ua: string): string {
  if (/^zek/i.test(ua)) return 'CLI de Zek';
  const browser = [
    ['Zek-Desktop/', 'App de Zek'],
    ['Edg/', 'Edge'],
    ['OPR/', 'Opera'],
    ['Firefox/', 'Firefox'],
    ['Chrome/', 'Chrome'],
    ['Safari/', 'Safari'],
  ].find(([k = '']) => ua.includes(k))?.[1];
  const os = [
    ['Android', 'Android'],
    ['iPhone', 'iPhone'],
    ['iPad', 'iPad'],
    ['Windows', 'Windows'],
    ['Mac OS', 'macOS'],
    ['Linux', 'Linux'],
  ].find(([k = '']) => ua.includes(k))?.[1];
  return browser && os ? `${browser} en ${os}` : (browser ?? os ?? 'Dispositivo desconocido');
}
