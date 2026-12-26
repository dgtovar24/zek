/**
 * PDF mínimo de una página: texto con las fuentes estándar y un código QR.
 * Evita una dependencia grande para un archivo que contiene la clave maestra.
 */

export interface PdfText {
  text: string;
  x: number;
  y: number;
  size: number;
  font?: 'normal' | 'bold' | 'mono';
}

const fonts = { normal: 'F1', bold: 'F2', mono: 'F3' } as const;

// WinAnsi coincide con Latin-1 en todos los caracteres del español.
const escape = (s: string) => s.replace(/[\\()]/g, '\\$&').replace(/[^\x20-\xff]/g, '?');

export function buildPdf(texts: PdfText[], qr: { cells: boolean[][]; x: number; y: number; size: number }): Blob {
  const draw = texts.map((t) => `BT /${fonts[t.font ?? 'normal']} ${t.size} Tf ${t.x} ${t.y} Td (${escape(t.text)}) Tj ET`);
  const cell = qr.size / qr.cells.length;
  qr.cells.forEach((row, i) =>
    row.forEach((on, j) => {
      if (on) draw.push(`${(qr.x + j * cell).toFixed(3)} ${(qr.y + qr.size - (i + 1) * cell).toFixed(3)} ${(cell + 0.02).toFixed(3)} ${(cell + 0.02).toFixed(3)} re f`);
    }),
  );
  const content = draw.join('\n');
  const font = (name: string) => `<< /Type /Font /Subtype /Type1 /BaseFont /${name} /Encoding /WinAnsiEncoding >>`;
  const objects = [
    '<< /Type /Catalog /Pages 2 0 R /Lang (es) >>',
    '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Resources << /Font << /F1 5 0 R /F2 6 0 R /F3 7 0 R >> >> >>',
    `<< /Length ${content.length} >>\nstream\n${content}\nendstream`,
    font('Helvetica'),
    font('Helvetica-Bold'),
    font('Courier-Bold'),
  ];
  let out = '%PDF-1.4\n';
  const offsets = objects.map((o, i) => {
    const at = out.length;
    out += `${i + 1} 0 obj\n${o}\nendobj\n`;
    return at;
  });
  const xref = out.length;
  out += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n${offsets.map((o) => `${String(o).padStart(10, '0')} 00000 n \n`).join('')}`;
  out += `trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`;
  return new Blob([Uint8Array.from(out, (c) => c.charCodeAt(0))], { type: 'application/pdf' });
}
