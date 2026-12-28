import AddRounded from '@mui/icons-material/AddRounded';
import ApartmentRounded from '@mui/icons-material/ApartmentRounded';
import CheckRounded from '@mui/icons-material/CheckRounded';
import FolderOpenRounded from '@mui/icons-material/FolderOpenRounded';
import GroupRounded from '@mui/icons-material/GroupRounded';
import HistoryRounded from '@mui/icons-material/HistoryRounded';
import KeyRounded from '@mui/icons-material/KeyRounded';
import LayersRounded from '@mui/icons-material/LayersRounded';
import LockOpenRounded from '@mui/icons-material/LockOpenRounded';
import LogoutRounded from '@mui/icons-material/LogoutRounded';
import PersonRounded from '@mui/icons-material/PersonRounded';
import RateReviewRounded from '@mui/icons-material/RateReviewRounded';
import ShieldRounded from '@mui/icons-material/ShieldRounded';
import TerminalRounded from '@mui/icons-material/TerminalRounded';
import UnfoldMoreRounded from '@mui/icons-material/UnfoldMoreRounded';
import type { SvgIconComponent } from '@mui/icons-material';
import { Avatar, Badge, Box, Button, ButtonBase, Divider, ListSubheader, Menu, MenuItem, Stack, Typography } from '@mui/material';
import { type ReactNode, useState } from 'react';
import { NavLink, useLocation, useNavigate, useParams } from 'react-router';
import { api, messageOf } from '../api/client';
import { useCurrentOrg, useProjects, useUser } from '../api/hooks';
import { lockEverywhere } from '../shared/hooks/useAutoLock';
import { signOut } from '../features/auth/session';
import { CreateProjectDialog } from '../features/projects/CreateProjectDialog';
import { CreateOrgDialog } from '../features/settings/CreateOrgDialog';
import { Logo } from '../shared/ui/Logo';
import { IconAction } from '../shared/ui/basics';
import { notify, useUi } from '../stores/ui';

/** Rail de navegación expandido de Material 3. */
export function NavRail({ onNavigate }: { onNavigate?: () => void }) {
  const me = useUser();
  const org = useCurrentOrg();
  const { projectId } = useParams();
  const { pathname } = useLocation();
  const project = useProjects(org?.id).data?.find((p) => p.id === projectId);
  const attention = (project?.pending_keys ?? 0) > 0;
  const base = `/projects/${projectId ?? ''}`;
  return (
    <Stack sx={{ height: '100%', px: 1.5, py: 2, boxSizing: 'border-box', overflowY: 'auto' }} onClick={(e) => (e.target as Element).closest('a') && onNavigate?.()}>
      <Stack direction="row" sx={{ alignItems: 'center', gap: 1.5, px: 1, mb: 2 }}>
        <Logo size={36} />
        <Typography component="span" sx={{ font: 'var(--md-sys-typescale-title-large)' }}>Zek</Typography>
      </Stack>
      <Switcher />
      <Stack component="nav" aria-label="Principal" sx={{ mt: 2, flex: 1, gap: 0.25 }}>
        {projectId ? (
          <>
            <Destination to={`${base}/secrets`} icon={KeyRounded}>Secretos</Destination>
            <Destination to={`${base}/environments`} icon={LayersRounded}>Entornos</Destination>
            {((project?.changes ?? 0) > 0 || pathname.endsWith('/changes')) && (
              <Destination to={`${base}/changes`} icon={RateReviewRounded} end={!!project?.changes && <Count value={project.changes} alert={false} />}>Propuestas</Destination>
            )}
            <Destination to={`${base}/members`} icon={GroupRounded} end={project && <Count value={project.members} alert={attention} hint={attention ? 'hay claves pendientes de aprobar' : undefined} />}>Miembros y accesos</Destination>
            <Destination to={`${base}/tokens`} icon={TerminalRounded}>Service Tokens y CLI</Destination>
            {project?.role === 'admin' && <Destination to={`${base}/audit-logs`} icon={HistoryRounded}>Auditoría</Destination>}
          </>
        ) : (
          <Destination to="/projects" icon={FolderOpenRounded}>Proyectos</Destination>
        )}
        <Divider sx={{ my: 1.5, mx: 1 }} />
        <Destination to="/security/keys" icon={ShieldRounded}>Claves y recuperación</Destination>
        {org?.role === 'admin' && (
          <>
            <Destination to="/settings/organization" icon={ApartmentRounded}>Organización</Destination>
            {!projectId && <Destination to="/org/audit-logs" icon={HistoryRounded}>Auditoría</Destination>}
          </>
        )}
      </Stack>
      <Stack sx={{ gap: 1, pt: 2 }}>
        <Button variant="contained" color="secondary" startIcon={<LockOpenRounded />} onClick={lockEverywhere} sx={{ justifyContent: 'flex-start', minHeight: 56, borderRadius: 'var(--md-sys-shape-corner-large)' }}>
          <Box component="span" sx={{ textAlign: 'left', lineHeight: 1.25 }}>
            Bloquear bóveda ahora
            <Box component="span" sx={{ display: 'block', font: 'var(--md-sys-typescale-body-small)' }}>Desbloqueada en memoria</Box>
          </Box>
        </Button>
        <Stack direction="row" sx={{ alignItems: 'center' }}>
          <ButtonBase component={NavLink} to="/settings/account" sx={{ flex: 1, minWidth: 0, justifyContent: 'flex-start', gap: 1.5, p: 1, borderRadius: 'var(--md-sys-shape-corner-full)', '&:hover, &.active': { bgcolor: 'var(--md-sys-color-surface-container-highest)' } }}>
            <Avatar aria-hidden sx={{ width: 40, height: 40, bgcolor: 'var(--md-sys-color-tertiary-container)', color: 'var(--md-sys-color-on-tertiary-container)' }}>{me.display_name.charAt(0).toUpperCase() || <PersonRounded />}</Avatar>
            <Box sx={{ minWidth: 0, textAlign: 'left' }}>
              <Typography variant="subtitle2" noWrap>{me.display_name}</Typography>
              <Typography variant="caption" component="div" color="textSecondary" noWrap>{me.username}</Typography>
            </Box>
          </ButtonBase>
          <IconAction label="Cerrar sesión" icon={LogoutRounded} onClick={() => void signOut().catch((e: unknown) => notify(messageOf(e), 'error'))} />
        </Stack>
      </Stack>
    </Stack>
  );
}

function Count({ value, alert, hint }: { value: number; alert: boolean; hint?: string | undefined }) {
  return (
    <Badge color="error" variant="dot" invisible={!alert}>
      <Typography component="span" variant="body2">{value}{hint && <span className="visually-hidden">, {hint}</span>}</Typography>
    </Badge>
  );
}

function Destination({ to, icon: Icon, end, children }: { to: string; icon: SvgIconComponent; end?: ReactNode; children: ReactNode }) {
  return (
    <ButtonBase
      component={NavLink} to={to}
      sx={{
        position: 'relative', isolation: 'isolate', justifyContent: 'flex-start', gap: 1.5, minHeight: 52, px: 2, borderRadius: 'var(--md-sys-shape-corner-full)',
        font: 'var(--md-sys-typescale-label-large)', color: 'text.secondary',
        '&::before': { content: '""', position: 'absolute', inset: 0, zIndex: -1, borderRadius: 'inherit', bgcolor: 'var(--md-sys-color-secondary-container)', transform: 'scaleX(0.4)', opacity: 0, transition: 'transform var(--md-sys-motion-spatial-fast), opacity var(--md-sys-motion-effects-fast)' },
        '&:hover': { bgcolor: 'color-mix(in srgb, var(--md-sys-color-on-surface) 8%, transparent)' },
        '&.active': { color: 'var(--md-sys-color-on-secondary-container)', '&::before': { transform: 'none', opacity: 1 } },
      }}
    >
      <Icon />
      <Box component="span" sx={{ flex: 1, textAlign: 'left' }}>{children}</Box>
      {end}
    </ButtonBase>
  );
}

/** Selector de organización y proyecto. */
function Switcher() {
  const me = useUser();
  const org = useCurrentOrg();
  const projects = useProjects(org?.blocked ? undefined : org?.id).data ?? [];
  const { projectId } = useParams();
  const project = projects.find((p) => p.id === projectId);
  const navigate = useNavigate();
  const setOrg = useUi((s) => s.setOrg);
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const [creating, setCreating] = useState<'project' | 'org' | null>(null);
  const go = (path: string) => {
    setAnchor(null);
    void navigate(path);
  };
  const chooseOrg = (id: string) => {
    setOrg(id);
    void api('PATCH', '/me', { last_org_id: id }).catch(() => undefined);
    go('/projects');
  };
  return (
    <>
      <ButtonBase
        onClick={(e) => setAnchor(e.currentTarget)} aria-haspopup="menu" aria-expanded={!!anchor}
        sx={{ width: '100%', justifyContent: 'flex-start', gap: 1.5, p: 1.5, borderRadius: 'var(--md-sys-shape-corner-large)', bgcolor: 'var(--md-sys-color-surface-container-highest)', textAlign: 'left' }}
      >
        <Box sx={{ minWidth: 0, flex: 1 }}>
          <Typography variant="subtitle1" component="span" noWrap sx={{ display: 'block' }}>{project?.name ?? 'Todos los proyectos'}</Typography>
          <Typography variant="caption" component="div" color="textSecondary" noWrap>{org?.name ?? 'Sin organización'}</Typography>
        </Box>
        <UnfoldMoreRounded sx={{ color: 'text.secondary' }} />
      </ButtonBase>
      <Menu open={!!anchor} anchorEl={anchor} onClose={() => setAnchor(null)} slotProps={{ paper: { sx: { width: 300, maxHeight: 480 } } }}>
        {me.orgs.length > 1 && [
          <ListSubheader key="orgs" sx={{ bgcolor: 'transparent' }}>Organización</ListSubheader>,
          ...me.orgs.map((o) => (
            <MenuItem key={o.id} selected={o.id === org?.id} onClick={() => chooseOrg(o.id)}>
              <Box component="span" sx={{ flex: 1 }}>{o.name}</Box>
              {o.id === org?.id && <CheckRounded fontSize="small" />}
            </MenuItem>
          )),
          <Divider key="line" />,
        ]}
        <ListSubheader sx={{ bgcolor: 'transparent' }}>Proyecto</ListSubheader>
        {projects.map((p) => (
          <MenuItem key={p.id} selected={p.id === projectId} onClick={() => go(`/projects/${p.id}/secrets`)}>
            <Box component="span" sx={{ flex: 1, overflow: 'hidden', textOverflow: 'ellipsis' }}>{p.name}</Box>
            {p.id === projectId && <CheckRounded fontSize="small" />}
          </MenuItem>
        ))}
        <Divider />
        <MenuItem onClick={() => go('/projects')}><FolderOpenRounded fontSize="small" /> Ver todos los proyectos</MenuItem>
        {org && !org.blocked && <MenuItem onClick={() => { setAnchor(null); setCreating('project'); }}><AddRounded fontSize="small" /> Nuevo proyecto</MenuItem>}
        {me.is_instance_admin && <MenuItem onClick={() => { setAnchor(null); setCreating('org'); }}><ApartmentRounded fontSize="small" /> Nueva organización</MenuItem>}
      </Menu>
      {creating === 'project' && <CreateProjectDialog onClose={() => setCreating(null)} />}
      {creating === 'org' && <CreateOrgDialog onClose={() => setCreating(null)} />}
    </>
  );
}
