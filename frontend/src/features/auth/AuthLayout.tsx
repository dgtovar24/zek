import { Box, Stack, Typography } from '@mui/material';
import { type ReactNode, useEffect } from 'react';
import { Logo } from '../../shared/ui/Logo';

/** Marco de las pantallas sin bóveda: la marca a un lado y una sola tarea al otro. */
export function AuthLayout({ title, intro, children }: { title: string; intro?: ReactNode; children: ReactNode }) {
  useEffect(() => {
    document.title = `${title} · Zek`;
  }, [title]);
  return (
    <Box sx={{ minHeight: '100dvh', display: 'grid', gridTemplateColumns: { xs: 'minmax(0, 1fr)', md: 'minmax(0, 5fr) minmax(0, 6fr)' }, p: { md: 2 }, boxSizing: 'border-box' }}>
      <Box
        aria-hidden
        sx={{
          display: { xs: 'none', md: 'flex' }, flexDirection: 'column', justifyContent: 'space-between', p: 5, overflow: 'hidden', position: 'relative',
          borderRadius: 'var(--md-sys-shape-corner-extra-large)', bgcolor: 'var(--md-sys-color-primary-container)', color: 'var(--md-sys-color-on-primary-container)',
        }}
      >
        <Logo size={56} />
        <Vault />
        <Typography sx={{ font: 'var(--md-sys-typescale-display-small)', maxWidth: '14ch', textWrap: 'balance' }}>El servidor guarda. Solo tú lees.</Typography>
      </Box>
      <Stack component="main" sx={{ alignItems: 'center', justifyContent: { xs: 'flex-start', sm: 'center' }, px: { xs: 2.5, sm: 4 }, py: { xs: 4, sm: 5 } }}>
        <Stack sx={{ width: '100%', maxWidth: 440, gap: 3 }}>
          <Box sx={{ display: { md: 'none' } }}><Logo /></Box>
          <Box>
            <Typography variant="h1">{title}</Typography>
            {intro && <Typography component="div" color="textSecondary" sx={{ mt: 1 }}>{intro}</Typography>}
          </Box>
          {children}
        </Stack>
      </Stack>
    </Box>
  );
}

/** Tres anillos, una clave por entorno. Se abren al entrar y se quedan quietos. */
function Vault() {
  const ring = (r: number, gap: number, delay: number, turn: number) => (
    <circle
      cx="160" cy="160" r={r} fill="none" stroke="currentColor" strokeWidth="26" strokeLinecap="round" pathLength="100" strokeDasharray={`${100 - gap} ${gap}`}
      style={{ transformOrigin: 'center', transform: `rotate(${turn}deg)`, animation: `zek-turn 900ms var(--md-sys-motion-easing-emphasized-decelerate) ${delay}ms backwards` }}
    />
  );
  return (
    <Box component="svg" viewBox="0 0 320 320" sx={{ width: 'min(100%, 380px)', alignSelf: 'center', my: 4, '@keyframes zek-turn': { from: { transform: 'rotate(-160deg)', opacity: 0 } } }}>
      <g opacity=".16">{ring(140, 22, 0, -30)}</g>
      <g opacity=".34">{ring(100, 26, 90, 60)}</g>
      <g opacity=".7">{ring(60, 34, 180, 150)}</g>
      <circle cx="160" cy="160" r="22" fill="currentColor" />
    </Box>
  );
}
