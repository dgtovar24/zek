import CloudOffRounded from '@mui/icons-material/CloudOffRounded';
import { Box, Button, CircularProgress } from '@mui/material';
import { Navigate, Outlet, useLocation } from 'react-router';
import { useMe } from '../api/hooks';
import { StateView } from '../shared/ui/basics';
import { useUi } from '../stores/ui';
import { useVault } from '../stores/vault';

/** Adónde volver tras entrar o desbloquear. Solo rutas internas. */
function useFrom(): string {
  const { state } = useLocation() as { state: { from?: string } | null };
  const invited = useUi((s) => !!s.invite?.token);
  if (invited) return '/invite';
  const from = state?.from;
  return from?.startsWith('/') && !from.startsWith('//') ? from : '/projects';
}

function Waiting() {
  const { error, refetch, isFetching } = useMe();
  return (
    <Box sx={{ minHeight: '100dvh', display: 'grid', placeItems: 'center' }}>
      {error ? (
        <StateView icon={CloudOffRounded} tone="error" title="No se puede conectar con Zek" action={<Button variant="contained" loading={isFetching} loadingPosition="start" onClick={() => void refetch()}>Reintentar conexión</Button>}>
          Comprueba tu red o que el servidor esté en marcha.
        </StateView>
      ) : (
        <CircularProgress aria-label="Cargando" />
      )}
    </Box>
  );
}

/** Exige sesión HTTP. */
export function AuthGuard() {
  const { data } = useMe();
  const { pathname, search } = useLocation();
  if (data === undefined) return <Waiting />;
  if (data === null) return <Navigate to="/login" replace state={{ from: pathname === '/unlock' ? undefined : pathname + search }} />;
  return <Outlet />;
}

/** Exige además las claves en memoria. */
export function VaultUnlockedGuard() {
  const open = useVault((s) => s.identity !== null);
  const { pathname, search } = useLocation();
  return open ? <Outlet /> : <Navigate to="/unlock" replace state={{ from: pathname + search }} />;
}

/** /unlock: si la bóveda ya está abierta, vuelve a donde estabas. */
export function LockedOnly() {
  const open = useVault((s) => s.identity !== null);
  const from = useFrom();
  return open ? <Navigate to={from} replace /> : <Outlet />;
}

/** /login y similares: con la sesión iniciada no pintan nada. */
export function GuestOnly() {
  const { data } = useMe();
  const from = useFrom();
  if (data === undefined) return <Waiting />;
  return data ? <Navigate to={from} replace /> : <Outlet />;
}
