import DomainDisabledRounded from '@mui/icons-material/DomainDisabledRounded';
import PublicOffRounded from '@mui/icons-material/PublicOffRounded';
import SecurityRounded from '@mui/icons-material/SecurityRounded';
import { Button } from '@mui/material';
import type { ReactNode } from 'react';
import { Link, useLocation } from 'react-router';
import { useCurrentOrg } from '../api/hooks';
import { signOut } from '../features/auth/session';
import { StateView } from '../shared/ui/basics';

/** Explica por qué una política de la organización impide entrar y cómo resolverlo. */
export function OrgBlocked({ children }: { children: ReactNode }) {
  const org = useCurrentOrg();
  const { pathname } = useLocation();
  if (pathname === '/settings/account' || pathname === '/security/keys') return children;
  if (!org) {
    return <StateView icon={DomainDisabledRounded} tone="warning" title="No perteneces a ninguna organización">Pide a quien administra Zek que te envíe una invitación.</StateView>;
  }
  if (org.blocked === 'mfa_required') {
    return (
      <StateView icon={SecurityRounded} tone="warning" title={`${org.name} exige verificación en dos pasos`} action={<Button component={Link} to="/settings/account" variant="contained">Activarla en tu cuenta</Button>}>
        Actívala con una app autenticadora o una passkey y podrás entrar.
      </StateView>
    );
  }
  if (org.blocked === 'ip_blocked') {
    return <StateView icon={PublicOffRounded} tone="error" title="Tu red no está autorizada">{org.name} solo admite conexiones desde ciertas direcciones. Conéctate a la red de la empresa o a su VPN.</StateView>;
  }
  if (org.blocked === 'session_expired') {
    return <StateView icon={SecurityRounded} title="Tu sesión ha durado demasiado" action={<Button variant="contained" onClick={() => void signOut()}>Volver a iniciar sesión</Button>}>{org.name} limita la duración de las sesiones.</StateView>;
  }
  return children;
}
