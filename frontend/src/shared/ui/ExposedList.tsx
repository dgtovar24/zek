import { Alert, Box, Stack, Typography } from '@mui/material';
import { CopyButton } from './basics';

/** Claves cuyos valores conocía quien perdió el acceso, para cambiarlas en su proveedor. */
export function ExposedList({ groups }: { groups: { env: string; keys: string[] }[] }) {
  const filled = groups.filter((g) => g.keys.length > 0);
  if (filled.length === 0) return <Alert severity="success">No había ningún secreto expuesto.</Alert>;
  const text = filled.map((g) => `${g.env}\n${g.keys.map((k) => `- ${k}`).join('\n')}`).join('\n\n');
  return (
    <Stack sx={{ gap: 2 }}>
      <Alert severity="warning">Cambiar la clave de Zek no cambia las contraseñas que ya se vieron. Sustituye estos valores en cada proveedor.</Alert>
      <Box sx={{ position: 'relative', p: 2, borderRadius: 'var(--md-sys-shape-corner-large)', bgcolor: 'var(--md-sys-color-surface-container-highest)', maxHeight: 300, overflowY: 'auto' }}>
        <Box sx={{ position: 'absolute', top: 4, right: 4 }}><CopyButton text={text} label="Copiar la lista" /></Box>
        {filled.map((g) => (
          <Box key={g.env} sx={{ mb: 1.5 }}>
            <Typography variant="subtitle2">{g.env}</Typography>
            <Box component="ul" sx={{ m: 0, pl: 2.5 }}>{g.keys.map((k) => <li key={k}><Typography variant="mono" sx={{ overflowWrap: 'anywhere' }}>{k}</Typography></li>)}</Box>
          </Box>
        ))}
      </Box>
    </Stack>
  );
}
