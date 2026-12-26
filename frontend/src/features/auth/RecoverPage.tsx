import { zodResolver } from '@hookform/resolvers/zod';
import UploadFileRounded from '@mui/icons-material/UploadFileRounded';
import { Alert, Button, Link, Stack, TextField } from '@mui/material';
import { useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { Link as RouterLink, useNavigate } from 'react-router';
import { z } from 'zod';
import { messageOf } from '../../api/client';
import { parseRecoveryKey } from '../../crypto';
import type { Kit } from '../../shared/lib/recoveryKit';
import { checkNewPassword, NewPasswordFields, newPasswordShape } from '../../shared/ui/PasswordField';
import { notify } from '../../stores/ui';
import { KitStep } from './AccountForm';
import { AuthLayout } from './AuthLayout';
import { recover } from './session';

const schema = z.object({
  username: z.string().trim().min(1, 'Escribe tu usuario.'),
  key: z.string().refine((v) => parseRecoveryKey(v).then(() => true, () => false), 'La clave no es válida. Revisa que esté completa.'),
  ...newPasswordShape,
});

export default function RecoverPage() {
  const navigate = useNavigate();
  const [kit, setKit] = useState<Kit | null>(null);
  const [error, setError] = useState<string>();
  const { register, handleSubmit, setValue, setError: setField, control, formState } = useForm({ resolver: zodResolver(schema), defaultValues: { username: '', key: '', password: '', confirm: '' } });
  const { errors } = formState;
  const watched = useWatch({ control });

  const submit = handleSubmit(async (v) => {
    setError(undefined);
    try {
      if (!(await checkNewPassword(v, [v.username], (f, message) => setField(f, { message }, { shouldFocus: true })))) return;
      setKit(await recover(v.username, v.key, v.password));
    } catch (e) {
      setError(messageOf(e));
    }
  });
  const readFile = async (file: File | undefined) => {
    if (!file) return;
    if (file.size > 64 * 1024) {
      setField('key', { message: 'Sube el archivo TXT del kit. El PDF no se puede leer aquí: copia la clave o escanea su QR.' });
      return;
    }
    setValue('key', await file.text(), { shouldValidate: true });
  };

  if (kit) {
    return (
      <KitStep
        kit={kit}
        done="Iniciar sesión"
        onDone={async () => {
          notify('Contraseña restablecida. Entra con la nueva.');
          await navigate('/login', { replace: true });
        }}
      />
    );
  }
  return (
    <AuthLayout title="Recupera tu cuenta" intro="Con tu Recovery Kit puedes fijar una contraseña maestra nueva. Se cerrarán todas tus sesiones y recibirás un kit nuevo.">
      <Stack component="form" noValidate onSubmit={(e) => void submit(e)} sx={{ gap: 2.5 }}>
        <TextField label="Usuario" autoFocus fullWidth autoComplete="username" error={!!errors.username} helperText={errors.username?.message} slotProps={{ htmlInput: { spellCheck: false, autoCapitalize: 'off' } }} {...register('username')} />
        <Stack sx={{ gap: 1, alignItems: 'flex-start' }}>
          <TextField label="Clave de recuperación" placeholder="ZEK-RK-…" multiline minRows={3} maxRows={6} fullWidth autoComplete="off" error={!!errors.key} helperText={errors.key?.message} slotProps={{ inputLabel: { shrink: true }, htmlInput: { spellCheck: false, autoCapitalize: 'characters', 'data-1p-ignore': true, 'data-lpignore': 'true', sx: { fontFamily: 'var(--md-ref-typeface-mono)' } } }} {...register('key')} />
          <Button component="label" startIcon={<UploadFileRounded />}>
            Subir archivo TXT
            <input type="file" accept=".txt,text/plain" hidden onChange={(e) => { void readFile(e.target.files?.[0]); e.target.value = ''; }} />
          </Button>
        </Stack>
        <NewPasswordFields register={register} errors={errors} password={watched.password ?? ''} related={[watched.username ?? '']} label="Contraseña maestra nueva" />
        {error && <Alert severity="error">{error}</Alert>}
        <Button type="submit" variant="contained" size="large" loading={formState.isSubmitting} loadingPosition="start">Descifrar y restablecer contraseña</Button>
      </Stack>
      <Link component={RouterLink} to="/login">Volver a iniciar sesión</Link>
    </AuthLayout>
  );
}
