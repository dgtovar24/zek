import MenuRounded from '@mui/icons-material/MenuRounded';
import SearchRounded from '@mui/icons-material/SearchRounded';
import WifiOffRounded from '@mui/icons-material/WifiOffRounded';
import { Alert, Box, Button, Drawer, Link, Snackbar, SnackbarContent, Stack, useMediaQuery } from '@mui/material';
import { useIsFetching, useQueryClient } from '@tanstack/react-query';
import { Suspense, useEffect, useState } from 'react';
import { Outlet, useLocation } from 'react-router';
import { ApiError } from '../api/client';
import { useUser } from '../api/hooks';
import { useAutoLock } from '../shared/hooks/useAutoLock';
import { IconAction } from '../shared/ui/basics';
import { useUi } from '../stores/ui';
import { Alerts } from './Alerts';
import { Breadcrumbs } from './Breadcrumbs';
import { CommandPalette } from './CommandPalette';
import { NavRail } from './NavRail';
import { OrgBlocked } from './OrgBlocked';
import { TrustDialog } from './TrustDialog';

const railWidth = 280;

export function AppShell() {
  const me = useUser();
  useAutoLock(me.auto_lock_minutes);
  const wide = useMediaQuery('(min-width: 1000px)');
  const [open, setOpen] = useState(false);
  const { pathname } = useLocation();
  const setPalette = useUi((s) => s.setPalette);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setPalette(true);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [setPalette]);

  return (
    <Box sx={{ display: 'flex', minHeight: '100dvh', bgcolor: 'var(--md-sys-color-surface-container)' }}>
      <Link href="#contenido" sx={{ position: 'absolute', left: -9999, zIndex: 2000, bgcolor: 'background.paper', p: 1, '&:focus': { left: 8, top: 8 } }}>Saltar al contenido</Link>
      {wide ? (
        <Box sx={{ width: railWidth, flex: 'none', position: 'sticky', top: 0, height: '100dvh' }}><NavRail /></Box>
      ) : (
        <Drawer open={open} onClose={() => setOpen(false)} slotProps={{ paper: { sx: { width: railWidth, borderRadius: '0 var(--md-sys-shape-corner-extra-large) var(--md-sys-shape-corner-extra-large) 0' } } }}>
          <NavRail onNavigate={() => setOpen(false)} />
        </Drawer>
      )}
      <Box
        sx={{
          flex: 1, minWidth: 0, display: 'flex', flexDirection: 'column', bgcolor: 'var(--md-sys-color-surface)',
          m: wide ? '12px 12px 12px 0' : 0, borderRadius: wide ? 'var(--md-sys-shape-corner-extra-large)' : 0,
        }}
      >
        <Stack component="header" direction="row" sx={{ alignItems: 'center', gap: 1, px: { xs: 1, sm: 3 }, minHeight: 72 }}>
          {!wide && <IconAction label="Abrir navegación" icon={MenuRounded} onClick={() => setOpen(true)} />}
          <Box sx={{ flex: 1, minWidth: 0 }}><Breadcrumbs /></Box>
          <SearchButton onClick={() => setPalette(true)} />
          <Alerts />
        </Stack>
        <Connection />
        <Box
          component="main" id="contenido" tabIndex={-1} key={pathname}
          sx={{
            flex: 1, width: '100%', maxWidth: 1280, mx: 'auto', px: { xs: 2, sm: 4 }, pt: 1, pb: 12, boxSizing: 'border-box', outline: 'none',
            animation: 'zek-page 300ms var(--md-sys-motion-easing-emphasized-decelerate)', '@keyframes zek-page': { from: { opacity: 0, transform: 'translateY(8px)' } },
          }}
        >
          <OrgBlocked><Suspense><Outlet /></Suspense></OrgBlocked>
        </Box>
      </Box>
      <CommandPalette />
      <TrustDialog />
      <Toast />
    </Box>
  );
}

function SearchButton({ onClick }: { onClick: () => void }) {
  const compact = useMediaQuery('(max-width: 699px)');
  if (compact) return <IconAction label="Buscar" icon={SearchRounded} onClick={onClick} />;
  return (
    <Button
      onClick={onClick} startIcon={<SearchRounded />}
      sx={{ bgcolor: 'var(--md-sys-color-surface-container-high)', color: 'text.secondary', minWidth: 260, minHeight: 48, justifyContent: 'flex-start', '&:active': { borderRadius: 'var(--md-sys-shape-corner-full)' } }}
    >
      Buscar
      <Box component="kbd" sx={{ ml: 'auto', pl: 2, font: 'var(--md-sys-typescale-label-medium)' }}>{navigator.platform.startsWith('Mac') ? '⌘ K' : 'Ctrl K'}</Box>
    </Button>
  );
}

/** Aviso de conexión perdida, con salida. */
function Connection() {
  const client = useQueryClient();
  const fetching = useIsFetching() > 0;
  const [offline, setOffline] = useState(false);
  useEffect(
    () =>
      client.getQueryCache().subscribe((e) => {
        if (e.type !== 'updated') return;
        if (e.action.type === 'success') setOffline(false);
        if (e.action.type === 'error' || e.action.type === 'failed') setOffline(e.action.error instanceof ApiError && e.action.error.status === 0);
      }),
    [client],
  );
  if (!offline) return null;
  return (
    <Alert severity="warning" icon={<WifiOffRounded />} sx={{ mx: { xs: 2, sm: 4 }, mb: 2 }} action={<Button color="inherit" loading={fetching} onClick={() => void client.refetchQueries({ type: 'active' })}>Reintentar conexión</Button>}>
      Sin conexión con el servidor. Puedes seguir viendo lo que ya está descifrado.
    </Alert>
  );
}

function Toast() {
  const toast = useUi((s) => s.toast);
  const close = useUi((s) => s.closeToast);
  return (
    <Snackbar key={toast?.id} open={!!toast} autoHideDuration={toast?.severity === 'error' ? 8000 : 4000} onClose={(_, reason) => reason !== 'clickaway' && close()} anchorOrigin={{ vertical: 'bottom', horizontal: 'center' }}>
      <SnackbarContent message={toast?.text} role={toast?.severity === 'error' ? 'alert' : 'status'} />
    </Snackbar>
  );
}
