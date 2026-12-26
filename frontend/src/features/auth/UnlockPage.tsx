import FingerprintRounded from '@mui/icons-material/FingerprintRounded';
import LockClockRounded from '@mui/icons-material/LockClockRounded';
import { Alert, Avatar, Box, Button, Stack, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { type SubmitEvent, useState } from 'react';
import { api, messageOf } from '../../api/client';
import { useUser } from '../../api/hooks';
import type { Passkey } from '../../api/types';
import { PasswordField } from '../../shared/ui/PasswordField';
import { useVault } from '../../stores/vault';
import { AuthLayout } from './AuthLayout';
import { signOut, unlock, unlockWithPasskey } from './session';

export default function UnlockPage() {
  const me = useUser();
  const idle = useVault((s) => s.lockedByIdle);
  const passkeys = useQuery({ queryKey: ['passkeys'], queryFn: () => api<Passkey[]>('GET', '/me/passkeys'), enabled: me.passkeys > 0 });
  const usable = passkeys.data?.filter((p) => p.prf_keys) ?? [];
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState<'password' | 'passkey' | 'out' | null>(null);
  const [error, setError] = useState<string>();

  const run = async (kind: 'password' | 'passkey' | 'out', task: () => Promise<void>) => {
    setBusy(kind);
    setError(undefined);
    try {
      await task();
    } catch (e) {
      setError(messageOf(e));
    }
    setBusy(null);
  };

  return (
    <AuthLayout title="Desbloquea tu bóveda" intro="Tu sesión sigue abierta, pero las claves solo viven en la memoria de esta pestaña.">
      {idle && <Alert severity="info" icon={<LockClockRounded />}>Se bloqueó sola tras {me.auto_lock_minutes} minutos sin actividad.</Alert>}
      <Stack direction="row" sx={{ alignItems: 'center', gap: 2 }}>
        <Avatar aria-hidden sx={{ width: 48, height: 48, bgcolor: 'var(--md-sys-color-secondary-container)', color: 'var(--md-sys-color-on-secondary-container)' }}>{me.display_name.charAt(0).toUpperCase()}</Avatar>
        <Box sx={{ minWidth: 0 }}>
          <Typography variant="subtitle1" noWrap>{me.display_name}</Typography>
          <Typography variant="body2" color="textSecondary" noWrap>{me.username}</Typography>
        </Box>
      </Stack>
      <Stack component="form" noValidate onSubmit={(e: SubmitEvent) => { e.preventDefault(); void run('password', () => unlock(password)); }} sx={{ gap: 2.5 }}>
        <input type="text" name="username" autoComplete="username" value={me.username} readOnly hidden />
        <PasswordField label="Contraseña maestra" autoFocus autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
        {error && <Alert severity="error">{error}</Alert>}
        <Button type="submit" variant="contained" size="large" loading={busy === 'password'} loadingPosition="start" disabled={!password || busy !== null}>Desbloquear bóveda</Button>
      </Stack>
      {usable.length > 0 && (
        <Button variant="contained" color="secondary" size="large" startIcon={<FingerprintRounded />} loading={busy === 'passkey'} loadingPosition="start" disabled={busy !== null} onClick={() => void run('passkey', () => unlockWithPasskey(usable))}>Desbloquear con passkey</Button>
      )}
      <Button sx={{ alignSelf: 'flex-start' }} disabled={busy !== null} onClick={() => void run('out', signOut)}>Cerrar sesión y cambiar de cuenta</Button>
    </AuthLayout>
  );
}
