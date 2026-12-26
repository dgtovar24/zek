import AutorenewRounded from '@mui/icons-material/AutorenewRounded';
import CheckCircleOutlineRounded from '@mui/icons-material/CheckCircleOutlineRounded';
import GroupsRounded from '@mui/icons-material/GroupsRounded';
import KeyRounded from '@mui/icons-material/KeyRounded';
import NotificationsRounded from '@mui/icons-material/NotificationsRounded';
import SecurityRounded from '@mui/icons-material/SecurityRounded';
import type { SvgIconComponent } from '@mui/icons-material';
import { Badge, IconButton, ListItemIcon, ListItemText, Menu, MenuItem, Tooltip, Typography } from '@mui/material';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { useCurrentOrg, useProjects, useQuorum, useUser } from '../api/hooks';
import { plural } from '../shared/lib/format';

interface Notice {
  id: string;
  icon: SvgIconComponent;
  title: string;
  detail: string;
  to: string;
}

function useNotices(): Notice[] {
  const me = useUser();
  const org = useCurrentOrg();
  const active = org?.blocked ? undefined : org?.id;
  const projects = useProjects(active).data ?? [];
  const quorum = useQuorum(active).data;
  const out: Notice[] = [];
  for (const p of projects) {
    if (p.pending_keys) out.push({ id: `k${p.id}`, icon: KeyRounded, title: `${plural(p.pending_keys, 'clave')} por aprobar`, detail: `${p.name}: hay personas esperando acceso.`, to: `/projects/${p.id}/members` });
    if (p.rotations) out.push({ id: `r${p.id}`, icon: AutorenewRounded, title: 'Rotación recomendada', detail: `${p.name}: alguien perdió el acceso a ${plural(p.rotations, 'entorno')} cuya clave conoce.`, to: `/projects/${p.id}/environments` });
  }
  if (quorum?.enabled) {
    const waiting = quorum.requests.filter((r) => quorum.is_custodian && !r.approved_by_me && r.user_id !== me.id);
    if (waiting.length) out.push({ id: 'q', icon: GroupsRounded, title: 'Recuperación por quórum', detail: `${waiting[0]?.display_name ?? ''} necesita tu fragmento.`, to: '/security/keys' });
    if (quorum.uncovered.length) out.push({ id: 'u', icon: GroupsRounded, title: 'Entornos sin copia de recuperación', detail: `${plural(quorum.uncovered.length, 'entorno')} fuera del quórum.`, to: '/security/keys' });
  }
  if (!me.totp_enabled && me.passkeys === 0) out.push({ id: 'mfa', icon: SecurityRounded, title: 'Protege tu cuenta', detail: 'Activa la verificación en dos pasos.', to: '/settings/account' });
  else if (me.totp_enabled && me.backup_codes_left < 3) out.push({ id: 'codes', icon: SecurityRounded, title: `Quedan ${plural(me.backup_codes_left, 'código')} de respaldo`, detail: 'Vuelve a activar la app autenticadora para generar otros.', to: '/settings/account' });
  return out;
}

export function Alerts() {
  const notices = useNotices();
  const navigate = useNavigate();
  const [anchor, setAnchor] = useState<HTMLElement | null>(null);
  const label = notices.length ? `Avisos: ${notices.length}` : 'Avisos';
  return (
    <>
      <Tooltip title={label}>
        <IconButton aria-label={label} aria-haspopup="menu" onClick={(e) => setAnchor(e.currentTarget)}>
          <Badge badgeContent={notices.length} color="error"><NotificationsRounded /></Badge>
        </IconButton>
      </Tooltip>
      <Menu open={!!anchor} anchorEl={anchor} onClose={() => setAnchor(null)} slotProps={{ paper: { sx: { width: 360, maxWidth: 'calc(100vw - 32px)' } } }}>
        {notices.length === 0 && (
          <MenuItem disabled sx={{ opacity: '1 !important' }}><CheckCircleOutlineRounded color="success" /> <Typography>Todo en orden</Typography></MenuItem>
        )}
        {notices.map(({ id, icon: Icon, title, detail, to }) => (
          <MenuItem key={id} sx={{ alignItems: 'flex-start', whiteSpace: 'normal', py: 1.5 }} onClick={() => { setAnchor(null); void navigate(to); }}>
            <ListItemIcon sx={{ minWidth: '0 !important', mt: 0.5 }}><Icon /></ListItemIcon>
            <ListItemText primary={title} secondary={detail} slotProps={{ primary: { variant: 'subtitle2' }, secondary: { variant: 'body2' } }} />
          </MenuItem>
        ))}
      </Menu>
    </>
  );
}
