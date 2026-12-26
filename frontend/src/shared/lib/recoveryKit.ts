import { saveFile, saveText, slugify } from './files';
import { buildPdf } from './pdf';
import { qrCells } from './qr';

export interface Kit {
  username: string;
  /** Con formato ZEK-RK-… */
  key: string;
  createdAt: Date;
}

const when = (d: Date) => d.toLocaleDateString('es', { dateStyle: 'long' });
const steps = (origin: string) => [
  `1. Abre ${origin}/recover`,
  '2. Escribe tu usuario y esta clave, o sube el archivo de texto.',
  '3. Elige una contraseña maestra nueva. Este kit dejará de valer y recibirás otro.',
];
const warning = 'Quien tenga esta hoja y tu usuario puede entrar en tu bóveda. Guárdala fuera de línea.';

const fileName = (k: Kit) => `zek-recovery-kit-${slugify(k.username)}`;

export function saveKitText(k: Kit): void {
  const body = ['ZEK · RECOVERY KIT', '', `Usuario: ${k.username}`, `Creado: ${when(k.createdAt)}`, '', 'Clave de recuperación:', k.key, '', 'Cómo usarlo:', ...steps(location.origin), '', warning, ''];
  saveText(body.join('\n'), `${fileName(k)}.txt`);
}

export function saveKitPdf(k: Kit): void {
  const groups = k.key.replace('ZEK-RK-', '').split('-');
  const rows = [groups.slice(0, 5), groups.slice(5, 10), groups.slice(10)].map((g, i) => (i === 0 ? 'ZEK-RK-' : '') + g.join('-') + (i < 2 ? '-' : ''));
  const pdf = buildPdf(
    [
      { text: 'Zek', x: 56, y: 760, size: 28, font: 'bold' },
      { text: 'Recovery Kit', x: 56, y: 734, size: 16 },
      { text: 'Usuario', x: 56, y: 690, size: 10 },
      { text: k.username, x: 56, y: 672, size: 14, font: 'bold' },
      { text: 'Creado', x: 56, y: 644, size: 10 },
      { text: when(k.createdAt), x: 56, y: 626, size: 14, font: 'bold' },
      { text: 'Clave de recuperación', x: 56, y: 580, size: 10 },
      ...rows.map((text, i) => ({ text, x: 56, y: 556 - i * 24, size: 15, font: 'mono' as const })),
      { text: 'Cómo usarlo', x: 56, y: 460, size: 14, font: 'bold' },
      ...steps(location.origin).map((text, i) => ({ text, x: 56, y: 436 - i * 20, size: 11 })),
      { text: warning, x: 56, y: 350, size: 11, font: 'bold' },
    ],
    { cells: qrCells(k.key), x: 400, y: 620, size: 140 },
  );
  saveFile(pdf, `${fileName(k)}.pdf`);
}
