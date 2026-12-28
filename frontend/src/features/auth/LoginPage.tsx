import { zodResolver } from '@hookform/resolvers/zod';
import FingerprintRounded from '@mui/icons-material/FingerprintRounded';
import { Alert, Button, Divider, Link, Stack, TextField } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useForm } from 'react-hook-form';
import { Link as RouterLink, Navigate } from 'react-router';
import { z } from 'zod';
import { api, messageOf } from '../../api/client';
import { passkeysSupported } from '../../shared/lib/webauthn';
import { PasswordField } from '../../shared/ui/PasswordField';
import { useUi } from '../../stores/ui';
import { AuthLayout } from './AuthLayout';
import { type MfaStep, signIn, signInWithPasskey, verifyCode, verifyPasskey } from './session';

export const useStatus = () => useQuery({ queryKey: ['status'], queryFn: () => api<{ initialized: boolean }>('GET', '/status'), staleTime: Infinity });

const schema = z.object({ username: z.string().trim().min(1, 'Escribe tu usuario.'), password: z.string().min(1, 'Escribe tu contraseña maestra.') });

export default function LoginPage() {
  const status = useStatus();
  const [step, setStep] = useState<MfaStep | null>(null);
  if (status.data?.initialized === false) return <Navigate to="/setup" replace />;
  return step ? <SecondFactor step={step} onRestart={() => setStep(null)} /> : <Credentials onStep={setStep} />;
}

function Credentials({ onStep }: { onStep: (s: MfaStep) => void }) {
  const invited = useUi((s) => s.invite) !== null;
  const [error, setError] = useState<string>();
  const [passkey, setPasskey] = useState(false);
  const { register, handleSubmit, formState } = useForm({ resolver: zodResolver(schema), defaultValues: { username: '', password: '' } });

  const submit = handleSubmit(async (v) => {
    setError(undefined);
    try {
      const step = await signIn(v.username, v.password);
      if (step) onStep(step);
    } catch (e) {
      setError(messageOf(e));
    }
  });
  const enterWithPasskey = async () => {
    setError(undefined);
    setPasskey(true);
    try {
      await signInWithPasskey();
    } catch (e) {
      setError(messageOf(e));
      setPasskey(false);
    }
  };

  return (
    <AuthLayout title="Inicia sesión" intro={invited ? 'Entra en tu cuenta para aceptar la invitación.' : 'Tu contraseña maestra no sale de este equipo: el servidor nunca la recibe.'}>
      <Stack component="form" noValidate onSubmit={(e) => void submit(e)} sx={{ gap: 2.5 }}>
        <TextField label="Usuario" autoComplete="username" autoFocus fullWidth error={!!formState.errors.username} helperText={formState.errors.username?.message} slotProps={{ htmlInput: { autoCapitalize: 'off', spellCheck: false } }} {...register('username')} />
        <PasswordField label="Contraseña maestra" autoComplete="current-password" error={!!formState.errors.password} helperText={formState.errors.password?.message} {...register('password')} />
        {error && <Alert severity="error">{error}</Alert>}
        <Button type="submit" variant="contained" size="large" loading={formState.isSubmitting} loadingPosition="start" disabled={passkey}>Iniciar sesión</Button>
      </Stack>
      {passkeysSupported() && (
        <>
          <Divider>o</Divider>
          <Button variant="contained" color="secondary" size="large" startIcon={<FingerprintRounded />} loading={passkey} loadingPosition="start" onClick={() => void enterWithPasskey()}>Iniciar sesión con passkey</Button>
        </>
      )}
      <Stack sx={{ gap: 1 }}>
        <Link component={RouterLink} to="/recover">¿Olvidaste la contraseña? Usa tu Recovery Kit</Link>
        <Link component={RouterLink} to="/register">¿No tienes cuenta? Regístrate</Link>
      </Stack>
    </AuthLayout>
  );
}

function SecondFactor({ step, onRestart }: { step: MfaStep; onRestart: () => void }) {
  const [error, setError] = useState<string>();
  const [code, setCode] = useState('');
  const [busy, setBusy] = useState<'totp' | 'passkey' | null>(null);
  const run = async (method: 'totp' | 'passkey') => {
    setError(undefined);
    setBusy(method);
    try {
      await (method === 'totp' ? verifyCode(step, code) : verifyPasskey(step));
    } catch (e) {
      setError(messageOf(e));
      setCode('');
      setBusy(null);
    }
  };
  const totp = step.methods.includes('totp');
  const passkey = step.methods.includes('passkey');
  return (
    <AuthLayout title="Verificación en dos pasos" intro={totp ? 'Escribe el código de 6 cifras de tu app autenticadora o uno de tus códigos de respaldo.' : 'Confirma que eres tú con tu passkey.'}>
      {totp && (
        <Stack component="form" noValidate onSubmit={(e) => { e.preventDefault(); void run('totp'); }} sx={{ gap: 2.5 }}>
          <TextField label="Código" autoFocus fullWidth value={code} onChange={(e) => setCode(e.target.value)} autoComplete="one-time-code" slotProps={{ htmlInput: { inputMode: 'text', maxLength: 24, spellCheck: false, autoCapitalize: 'off' } }} />
          <Button type="submit" variant="contained" size="large" loading={busy === 'totp'} loadingPosition="start" disabled={code.trim().length < 6 || busy !== null}>Verificar</Button>
        </Stack>
      )}
      {passkey && !totp && !passkeysSupported() && <Alert severity="info">Aquí no se pueden usar passkeys. Entra desde un navegador y activa también una app autenticadora en Mi cuenta.</Alert>}
      {passkey && passkeysSupported() && (
        <Button variant="contained" color={totp ? 'secondary' : 'primary'} size="large" startIcon={<FingerprintRounded />} loading={busy === 'passkey'} loadingPosition="start" disabled={busy !== null} onClick={() => void run('passkey')}>Usar passkey</Button>
      )}
      {error && <Alert severity="error">{error}</Alert>}
      <Button onClick={onRestart} sx={{ alignSelf: 'flex-start' }}>Volver a empezar</Button>
    </AuthLayout>
  );
}
