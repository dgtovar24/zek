import { zodResolver } from '@hookform/resolvers/zod';
import CheckRounded from '@mui/icons-material/CheckRounded';
import { Alert, Button, Checkbox, FormControlLabel, Stack, TextField, Typography } from '@mui/material';
import { type ReactNode, useEffect, useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { useNavigate } from 'react-router';
import { z } from 'zod';
import { messageOf } from '../../api/client';
import { type Kit, saveKitPdf, saveKitText } from '../../shared/lib/recoveryKit';
import { copyText } from '../../shared/hooks/useClipboard';
import { CopyButton } from '../../shared/ui/basics';
import { checkNewPassword, NewPasswordFields, newPasswordShape } from '../../shared/ui/PasswordField';
import { Qr } from '../../shared/ui/Qr';
import { AuthLayout } from './AuthLayout';
import { createAccount, enterNewAccount, type NewAccount, normalizeUsername, usernamePattern } from './session';

const base = z.object({
  token: z.string().trim(),
  org: z.string().trim().max(128),
  displayName: z.string().trim().min(1, 'Escribe tu nombre.').max(128),
  username: z.string().transform(normalizeUsername).pipe(z.string().regex(usernamePattern, 'Entre 3 y 128 caracteres: letras sin tilde, números y . _ @ + -')),
  ...newPasswordShape,
});
const bootstrapSchema = base.extend({ token: z.string().trim().min(1, 'Pega el token de arranque.'), org: z.string().trim().min(1, 'Pon un nombre a la organización.').max(128) });

type AccountValues = z.output<typeof base>;

/** Alta de cuenta: datos primero y, después, el Recovery Kit obligatorio. */
export function AccountForm({ title, intro, username, bootstrap = false, submit, onEntered, footer }: { title: string; intro: ReactNode; username?: string; bootstrap?: boolean; submit: (v: AccountValues, user: unknown) => Promise<unknown>; onEntered?: () => Promise<void>; footer?: ReactNode }) {
  const navigate = useNavigate();
  const [account, setAccount] = useState<NewAccount | null>(null);
  const [error, setError] = useState<string>();
  const { register, handleSubmit, setError: setField, control, formState } = useForm({
    resolver: zodResolver(bootstrap ? bootstrapSchema : base),
    defaultValues: { token: '', org: '', displayName: '', username: username ?? '', password: '', confirm: '' },
  });
  const { errors } = formState;
  const watched = useWatch({ control });

  const onSubmit = handleSubmit(async (v) => {
    setError(undefined);
    try {
      if (!(await checkNewPassword(v, [v.username, v.displayName, v.org], (f, message) => setField(f, { message }, { shouldFocus: true })))) return;
      setAccount(await createAccount(v.username, v.displayName, v.password, (user) => submit(v, user)));
    } catch (e) {
      setError(messageOf(e));
    }
  });

  const enter = async (a: NewAccount) => {
    await enterNewAccount(a);
    await navigate('/projects', { replace: true });
    await onEntered?.();
  };

  if (account) return <KitStep kit={account.kit} done="Entrar en Zek" onDone={() => enter(account)} />;
  return (
    <AuthLayout title={title} intro={intro}>
      <Stack component="form" noValidate onSubmit={(e) => void onSubmit(e)} sx={{ gap: 2.5 }}>
        {bootstrap && (
          <>
            <TextField label="Token de arranque" autoFocus fullWidth autoComplete="off" error={!!errors.token} helperText={errors.token?.message ?? 'Aparece en la consola del servidor y vale 15 minutos.'} slotProps={{ htmlInput: { spellCheck: false, autoCapitalize: 'off' } }} {...register('token')} />
            <TextField label="Organización" fullWidth autoComplete="organization" error={!!errors.org} helperText={errors.org?.message} {...register('org')} />
          </>
        )}
        <TextField label="Nombre completo" autoFocus={!bootstrap} fullWidth autoComplete="name" error={!!errors.displayName} helperText={errors.displayName?.message} {...register('displayName')} />
        <TextField label="Usuario" fullWidth autoComplete="username" error={!!errors.username} helperText={errors.username?.message ?? (username ? 'La invitación es para este usuario.' : 'Con él iniciarás sesión. No se puede cambiar.')} slotProps={{ htmlInput: { spellCheck: false, autoCapitalize: 'off', readOnly: !!username } }} {...register('username')} />
        <NewPasswordFields register={register} errors={errors} password={watched.password ?? ''} related={[watched.username ?? '', watched.displayName ?? '', watched.org ?? '']} />
        {error && <Alert severity="error">{error}</Alert>}
        <Button type="submit" variant="contained" size="large" loading={formState.isSubmitting} loadingPosition="start">Crear cuenta y generar claves</Button>
      </Stack>
      {footer}
    </AuthLayout>
  );
}

/** Paso obligatorio: sin guardar el kit no se continúa. */
export function KitStep({ kit, done, onDone }: { kit: Kit; done: string; onDone: () => Promise<void> | void }) {
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  // El kit no se puede volver a ver: cerrar la pestaña por error sería perderlo.
  useEffect(() => {
    if (saved) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [saved]);
  const finish = async () => {
    setBusy(true);
    try {
      await onDone();
    } finally {
      setBusy(false);
    }
  };
  return (
    <AuthLayout title="Guarda tu Recovery Kit" intro="Es la única forma de volver a entrar si olvidas la contraseña maestra. Se muestra una sola vez.">
      <KitView kit={kit} />
      <FormControlLabel sx={{ alignItems: 'flex-start', mr: 0 }} control={<Checkbox checked={saved} onChange={(e) => setSaved(e.target.checked)} sx={{ mt: -1 }} />} label="Entiendo que Zek no puede recuperar mi contraseña si pierdo este kit." />
      <Button variant="contained" size="large" disabled={!saved} loading={busy} loadingPosition="start" startIcon={<CheckRounded />} onClick={() => void finish()}>{done}</Button>
    </AuthLayout>
  );
}

export function KitView({ kit }: { kit: Kit }) {
  return (
    <>
      <Stack direction={{ xs: 'column', sm: 'row' }} sx={{ gap: 2, alignItems: 'center', p: 2, borderRadius: 'var(--md-sys-shape-corner-extra-large)', bgcolor: 'var(--md-sys-color-surface-container-high)' }}>
        <Qr text={kit.key} label="Clave de recuperación en código QR" size={148} />
        <Stack sx={{ minWidth: 0, flex: 1 }}>
          <Stack direction="row" sx={{ alignItems: 'center', justifyContent: 'space-between' }}>
            <Typography variant="subtitle2">Clave de recuperación</Typography>
            <CopyButton text={kit.key} label="Copiar clave de recuperación" />
          </Stack>
          <Typography variant="mono" data-testid="recovery-key" sx={{ overflowWrap: 'anywhere', lineHeight: 1.6 }}>{kit.key}</Typography>
        </Stack>
      </Stack>
      <Stack direction="row" sx={{ gap: 1, flexWrap: 'wrap' }}>
        <Button variant="contained" color="secondary" onClick={() => saveKitPdf(kit)}>Descargar PDF</Button>
        <Button variant="contained" color="secondary" onClick={() => saveKitText(kit)}>Descargar TXT</Button>
        <Button variant="outlined" onClick={() => void copyText(kit.key, 'Clave de recuperación copiada')}>Copiar clave</Button>
      </Stack>
    </>
  );
}
