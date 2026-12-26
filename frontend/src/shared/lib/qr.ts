import qrcode from 'qrcode-generator';

/** Matriz de un código QR, sin dibujar. */
export function qrCells(text: string): boolean[][] {
  const qr = qrcode(0, 'M');
  qr.addData(text);
  qr.make();
  const n = qr.getModuleCount();
  return Array.from({ length: n }, (_, i) => Array.from({ length: n }, (_, j) => qr.isDark(i, j)));
}
