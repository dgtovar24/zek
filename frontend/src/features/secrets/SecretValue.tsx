import { Box } from '@mui/material';

export const mask = '••••••••••••';

/** Oculto se escribe una máscara fija: ni la longitud se revela. */
export function SecretValue({ value, visible, clamp }: { value: string; visible: boolean; clamp?: boolean }) {
  return (
    <Box
      component="span" translate="no" className={clamp ? 'clamp' : undefined}
      {...(!visible && { role: 'img', 'aria-label': 'Valor oculto' })}
      sx={{
        fontFamily: 'var(--md-ref-typeface-mono)', fontSize: '0.875rem', lineHeight: 1.5, overflowWrap: 'anywhere', whiteSpace: 'pre-wrap',
        color: visible ? 'text.primary' : 'text.secondary',
      }}
    >
      {visible ? value || '(vacío)' : mask}
    </Box>
  );
}
