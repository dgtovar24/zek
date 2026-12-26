import LinkRounded from '@mui/icons-material/LinkRounded';
import { Button, Link, Typography } from '@mui/material';
import { Link as RouterLink, Navigate } from 'react-router';
import { api } from '../../api/client';
import { ErrorAlert } from '../../shared/ui/basics';
import { useUi } from '../../stores/ui';
import { AccountForm } from './AccountForm';
import { AuthLayout } from './AuthLayout';
import { useInvitation } from './InvitePage';
import { useStatus } from './LoginPage';

const toLogin = <Link component={RouterLink} to="/login">¿Ya tienes cuenta? Inicia sesión</Link>;

/** El registro está cerrado: solo se entra con una invitación. */
export default function RegisterPage() {
  const invite = useUi((s) => s.invite);
  const setInvite = useUi((s) => s.setInvite);
  const info = useInvitation();
  if (!invite) {
    return (
      <AuthLayout title="Necesitas una invitación" intro="Zek no admite registros abiertos. Pide a quien administra tu organización un enlace de invitación y ábrelo en este navegador.">
        <Typography variant="body2" color="textSecondary" sx={{ display: 'flex', gap: 1 }}><LinkRounded fontSize="small" /> El enlace vale una sola vez y caduca.</Typography>
        <Button component={RouterLink} to="/login" variant="contained" size="large">Volver a iniciar sesión</Button>
      </AuthLayout>
    );
  }
  if (info.error) return <AuthLayout title="Invitación no válida"><ErrorAlert error={info.error} />{toLogin}</AuthLayout>;
  if (!info.data) return null;
  return (
    <AccountForm
      title="Crea tu cuenta"
      intro={`Te unirás a ${info.data.org_name}. Tus claves se generan en este navegador.`}
      username={info.data.username}
      submit={(_, user) => api('POST', '/auth/register', { token: invite.token, user })}
      // El token ya no sirve; la huella de quien invitó, sí.
      onEntered={() => setInvite({ token: '', anchor: invite.anchor })}
      footer={toLogin}
    />
  );
}

/** Primer arranque: crea la organización y su administrador. */
export function SetupPage() {
  const status = useStatus();
  if (status.data?.initialized) return <Navigate to="/login" replace />;
  return (
    <AccountForm
      bootstrap
      title="Estrena Zek"
      intro="Crea la organización y su primera cuenta de administración."
      submit={(v, user) => api('POST', '/auth/bootstrap', { token: v.token, org_name: v.org, user })}
    />
  );
}
