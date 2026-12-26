import { zodResolver } from '@hookform/resolvers/zod';
import FingerprintRounded from '@mui/icons-material/FingerprintRounded';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useForm, useWatch } from 'react-hook-form';
import { z } from 'zod';
import { messageOf } from '../../api/client';
import { useCurrentOrg, useQuorum, useUser } from '../../api/hooks';
import { publicKeys } from '../../api/vault';
import { fingerprint } from '../../crypto';
import { copyText } from '../../shared/hooks/useClipboard';
import { dateTime } from '../../shared/lib/format';
import type { Kit } from '../../shared/lib/recoveryKit';
import { Fingerprint, PageHeader, Section } from '../../shared/ui/basics';
import { PasswordDialog } from '../../shared/ui/dialogs';
import { checkNewPassword, NewPasswordFields, newPasswordShape, PasswordField } from '../../shared/ui/PasswordField';
import { notify } from '../../stores/ui';
import { KitView } from '../auth/AccountForm';
import { changePassword, regenerateKit } from '../auth/session';
import { QuorumDuties } from './QuorumSection';

export default function KeysPage() {
  const me = useUser();
  const org = useCurrentOrg();
  const quorum = useQuorum(org?.blocked ? undefined : org?.id).data;
  const print = useQuery({ queryKey: ['fingerprint', me.username, me.enc_public_key, me.sign_public_key], queryFn: () => fingerprint(publicKeys(me), me.username), staleTime: Infinity }).data ?? '';
  const [asking, setAsking] = useState(false);
  const [kit, setKit] = useState<Kit | null>(null);

  return (
    <>
      <PageHeader title="Claves y recuperación" />
      <Section title="Tu identidad criptográfica" description="Otras personas usan esta huella para comprobar que tu clave pública es tuya. Léesela en persona o por llamada; no es secreta.">
        {print && <Fingerprint value={print} />}
        <Stack direction="row" sx={{ gap: 1, flexWrap: 'wrap' }}>
          <Button variant="contained" color="secondary" startIcon={<FingerprintRounded />} onClick={() => void copyText(print, 'Huella copiada')}>Copiar huella</Button>
          <Button variant="outlined" onClick={() => void copyText(`X25519 ${me.enc_public_key}\nEd25519 ${me.sign_public_key}`, 'Clave pública copiada')}>Copiar clave pública</Button>
        </Stack>
      </Section>
      <Section title="Recovery Kit" description="Es lo único que te devuelve el acceso si olvidas la contraseña maestra.">
        <Typography>Kit vigente creado el {dateTime(me.recovery_created_at)}.</Typography>
        <Button variant="contained" color="secondary" onClick={() => setAsking(true)}>Regenerar y descargar nuevo Recovery Kit</Button>
      </Section>
      <PasswordSection />
      {quorum?.enabled && (quorum.is_custodian || quorum.uncovered.length > 0) && (
        <Section title="Recuperación de la organización" description={quorum.is_custodian ? 'Guardas un fragmento de la clave de recuperación. Entrégalo solo si has hablado con quien lo pide.' : 'Tienes claves que el quórum aún no puede recuperar.'}>
          <QuorumDuties q={quorum} />
          {quorum.requests.length === 0 && quorum.uncovered.length === 0 && <Typography color="textSecondary">No hay solicitudes pendientes.</Typography>}
        </Section>
      )}
      {asking && (
        <PasswordDialog title="Regenerar Recovery Kit" submit="Generar kit nuevo" onClose={() => setAsking(false)} onConfirm={async (own) => { setKit(await regenerateKit(own)); setAsking(false); }}>
          <Typography>El kit anterior dejará de funcionar en cuanto se cree el nuevo.</Typography>
        </PasswordDialog>
      )}
      {kit && (
        <Dialog open aria-labelledby="kit-title">
          <DialogTitle id="kit-title">Guarda tu Recovery Kit</DialogTitle>
          <DialogContent><Stack sx={{ gap: 2 }}><Alert severity="warning">Se muestra una sola vez. Destruye el kit anterior.</Alert><KitView kit={kit} /></Stack></DialogContent>
          <DialogActions><Button variant="contained" onClick={() => setKit(null)}>Ya lo he guardado</Button></DialogActions>
        </Dialog>
      )}
    </>
  );
}

const schema = z.object({ current: z.string().min(1, 'Escribe tu contraseña actual.'), ...newPasswordShape });

function PasswordSection() {
  const me = useUser();
  const [error, setError] = useState<string>();
  const { register, control, handleSubmit, reset, setError: fail, formState } = useForm({ resolver: zodResolver(schema), defaultValues: { current: '', password: '', confirm: '' } });
  const { errors } = formState;
  const password = useWatch({ control, name: 'password' });
  const submit = handleSubmit(async (v) => {
    setError(undefined);
    if (!(await checkNewPassword(v, [me.username, me.display_name], (f, message) => fail(f, { message })))) return;
    try {
      await changePassword(v.current, v.password);
      reset();
      notify('Contraseña actualizada. Se han cerrado tus demás sesiones.');
    } catch (e) {
      setError(messageOf(e));
    }
  });
  return (
    <Section title="Cambiar contraseña maestra" description="Tu clave privada se vuelve a cifrar en este navegador. No hace falta volver a cifrar los proyectos, y tu Recovery Kit sigue sirviendo.">
      <Stack component="form" noValidate onSubmit={(e) => void submit(e)} sx={{ gap: 2.5, width: '100%', maxWidth: 480 }}>
        <input type="text" name="username" autoComplete="username" value={me.username} readOnly hidden />
        <PasswordField label="Contraseña maestra actual" autoComplete="current-password" error={!!errors.current} helperText={errors.current?.message} {...register('current')} />
        <NewPasswordFields label="Nueva contraseña maestra" register={register} errors={errors} password={password} related={[me.username, me.display_name]} />
        {error && <Alert severity="error">{error}</Alert>}
        <Button type="submit" variant="contained" loading={formState.isSubmitting} loadingPosition="start" sx={{ alignSelf: 'flex-start' }}>Actualizar contraseña y volver a cifrar la clave</Button>
      </Stack>
    </Section>
  );
}
