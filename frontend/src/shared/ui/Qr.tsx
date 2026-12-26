import { Box } from '@mui/material';
import { qrCells } from '../lib/qr';

/** QR dibujado como SVG. Siempre negro sobre blanco para que se lea en oscuro. */
export function Qr({ text, label, size = 200 }: { text: string; label: string; size?: number }) {
  const cells = qrCells(text);
  const n = cells.length + 8;
  const d = cells.flatMap((row, i) => row.flatMap((on, j) => (on ? [`M${j + 4} ${i + 4}h1v1h-1z`] : []))).join('');
  return (
    <Box component="svg" role="img" aria-label={label} viewBox={`0 0 ${n} ${n}`} shapeRendering="crispEdges" sx={{ width: size, height: size, borderRadius: 'var(--md-sys-shape-corner-large)', flex: 'none' }}>
      <rect width={n} height={n} fill="#fff" />
      <path d={d} fill="#000" />
    </Box>
  );
}
