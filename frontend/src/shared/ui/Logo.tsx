import { Box } from '@mui/material';

export function Logo({ size = 40 }: { size?: number }) {
  return (
    <Box component="svg" viewBox="0 0 48 48" aria-hidden sx={{ width: size, height: size, flex: 'none', color: 'primary.main' }}>
      <rect width="48" height="48" rx="14" fill="currentColor" />
      <path d="M14 15h20v4.2L21.2 31H34v4H14v-4.2L26.8 19H14z" fill="var(--md-sys-color-on-primary)" />
    </Box>
  );
}
