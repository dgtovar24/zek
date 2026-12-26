import { Alert, Button, Stack, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { Link as RouterLink, useLocation, useNavigate, useParams } from 'react-router';
import { api, messageOf } from '../../api/client';
import { useMe } from '../../api/hooks';
import { queryClient } from '../../api/query';
import type { ProjectRole, Signer } from '../../api/types';
import { pinInviter } from '../../api/vault';
import { dateTime } from '../../shared/lib/format';
import { ErrorAlert } from '../../shared/ui/basics';
import { roleNames } from '../../shared/ui/roles';
import { notify, useUi } from '../../stores/ui';
import { useVault } from '../../stores/vault';
import { AuthLayout } from './AuthLayout';
import { signOut } from './session';

interface InvitationInfo {
  org_name: string;
  username: string;
  expires_at: string;
  project_role: ProjectRole | null;
  project_name?: string;
  invited_by?: string;
  inviter?: Signer;
  account_exists: boolean;
}

export function useInvitation() {
  const token = useUi((s) => s.invite?.token);
  return useQuery({ queryKey: ['invitation', token], queryFn: () => api<InvitationInfo>('POST', '/auth/invitations/lookup', { token }), enabled: !!token, retry: false, staleTime: Infinity });
}

/** Tras aceptar, el token ya no sirve; la huella del enlace fija a quien invitó. */
export async function closeInvitation(inviter: Signer | undefined): Promise<void> {
  const { invite, setInvite } = useUi.getState();
  setInvite(null);
  if (!inviter || !invite?.anchor || !useVault.getState().identity) return;
  if (!(await pinInviter(inviter, invite.anchor))) notify(`La clave de ${inviter.username} no es la del enlace que te envió. Avísale antes de usar secretos: alguien puede haber manipulado el servidor.`, 'error');
}

export default function InvitePage() {
  const { token } = useParams();
  const { hash } = useLocation();
  const navigate = useNavigate();
  const invite = useUi((s) => s.invite);
  const setInvite = useUi((s) => s.setInvite);
  const me = useMe();
  const info = useInvitation();
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  // El token es una credencial: pasa a la RAM y desaparece de la barra y del historial.
  useEffect(() => {
    if (!token) return;
    setInvite({ token, anchor: /^#\d{30}$/.test(hash) ? hash.slice(1) : '' });
    void navigate('/invite', { replace: true });
  }, [token, hash, setInvite, navigate]);

  if (token) return null;
  if (!invite?.token) {
    return (
      <AuthLayout title="Abre de nuevo el enlace" intro="Por seguridad, Zek no guarda la invitación al recargar la página. Vuelve a abrir el enlace que te enviaron.">
        <Button component={RouterLink} to="/login" variant="contained" size="large">Ir a iniciar sesión</Button>
      </AuthLayout>
    );
  }
  if (info.error) return <AuthLayout title="Invitación no válida" intro="Pide otra a quien te invitó."><ErrorAlert error={info.error} /></AuthLayout>;
  if (!info.data) return null;

  const { org_name, username, expires_at, project_name, project_role, invited_by, account_exists } = info.data;
  const accept = async () => {
    setBusy(true);
    setError(undefined);
    try {
      const { org_id } = await api<{ org_id: string }>('POST', '/me/invitations/accept', { token: invite.token });
      useUi.getState().setOrg(org_id);
      await queryClient.invalidateQueries({ queryKey: ['me'] });
      await navigate('/projects', { replace: true });
      notify(`Ya formas parte de ${org_name}.`);
      await closeInvitation(info.data.inviter);
    } catch (e) {
      setError(messageOf(e));
      setBusy(false);
    }
  };

  return (
    <AuthLayout
      title={`Únete a ${org_name}`}
      intro={
        <>
          {invited_by ?? 'Quien administra la organización'} te invita
          {project_name && project_role ? <> al proyecto <strong>{project_name}</strong> como {roleNames[project_role].toLowerCase()}</> : ''}. La invitación es para <strong>{username}</strong> y caduca el {dateTime(expires_at)}.
        </>
      }
    >
      <Stack sx={{ gap: 2 }}>
        {me.data?.username === username ? (
          <Button variant="contained" size="large" loading={busy} loadingPosition="start" onClick={() => void accept()}>Aceptar invitación</Button>
        ) : me.data ? (
          <>
            <Typography>Has iniciado sesión como <strong>{me.data.username}</strong>, que no es la persona invitada.</Typography>
            <Button variant="contained" size="large" onClick={() => void signOut()}>Cerrar sesión y cambiar de cuenta</Button>
          </>
        ) : account_exists ? (
          <Button component={RouterLink} to="/login" state={{ from: '/invite' }} variant="contained" size="large">Iniciar sesión y aceptar</Button>
        ) : (
          <Button component={RouterLink} to="/register" variant="contained" size="large">Crear cuenta para aceptar</Button>
        )}
        {error && <Alert severity="error">{error}</Alert>}
      </Stack>
    </AuthLayout>
  );
}
