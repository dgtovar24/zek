import FingerprintRounded from '@mui/icons-material/FingerprintRounded';
import GppBadRounded from '@mui/icons-material/GppBadRounded';
import GroupAddRounded from '@mui/icons-material/GroupAddRounded';
import HourglassTopRounded from '@mui/icons-material/HourglassTopRounded';
import LockRounded from '@mui/icons-material/LockRounded';
import PersonAddRounded from '@mui/icons-material/PersonAddRounded';
import PersonRemoveRounded from '@mui/icons-material/PersonRemoveRounded';
import SearchOffRounded from '@mui/icons-material/SearchOffRounded';
import TuneRounded from '@mui/icons-material/TuneRounded';
import VerifiedUserRounded from '@mui/icons-material/VerifiedUserRounded';
import { Alert, Avatar, Box, Button, MenuItem, Stack, TextField, Typography } from '@mui/material';
import { useState } from 'react';
import { useMembers, useOrgId, useTrust, useUser } from '../../api/hooks';
import type { Environment, Member, ProjectRole } from '../../api/types';
import { pendingEnvs } from '../../api/vault';
import { plural } from '../../shared/lib/format';
import { ActionsMenu } from '../../shared/ui/ActionsMenu';
import { Loaded, PageHeader, StateView, Tag } from '../../shared/ui/basics';
import { EnvTag } from '../../shared/ui/env';
import { roleNames } from '../../shared/ui/roles';
import { matches, SearchField } from '../../shared/ui/SearchField';
import { useProjectContext } from '../projects/ProjectLayout';
import { roles } from './EnvAccess';
import { InvitationList } from './InvitationList';
import { InviteDialog } from './InviteDialog';
import { AccessDialog, AddMemberDialog, ApproveDialog, FingerprintDialog, RevokeDialog, usePeopleOutside } from './MemberDialogs';

type Dialog = { kind: 'invite' | 'add' } | { kind: 'approve'; members: Member[] } | { kind: 'access'; member: Member; role: ProjectRole } | { kind: 'print' | 'revoke'; member: Member } | null;

export default function MembersPage() {
  const project = useProjectContext();
  const query = useMembers(useOrgId(), project.id);
  const admin = project.role === 'admin';
  const outside = usePeopleOutside(query.data ?? [], admin && !!query.data);
  const [search, setSearch] = useState('');
  const [dialog, setDialog] = useState<Dialog>(null);
  const close = () => setDialog(null);

  const waiting = admin ? (query.data ?? []).filter((m) => pendingEnvs(m, project.environments).length > 0) : [];
  const approvable = waiting.filter((m) => pendingEnvs(m, project.environments).some((e) => e.has_key));

  return (
    <>
      <PageHeader
        title="Miembros y accesos"
        actions={
          admin && (
            <>
              {outside.length > 0 && <Button variant="outlined" startIcon={<GroupAddRounded />} onClick={() => setDialog({ kind: 'add' })}>Añadir del equipo</Button>}
              <Button variant="contained" startIcon={<PersonAddRounded />} onClick={() => setDialog({ kind: 'invite' })}>Invitar miembro</Button>
            </>
          )
        }
      />
      {approvable.length > 0 && (
        <Alert
          severity="warning" icon={<HourglassTopRounded />} sx={{ mb: 3 }}
          action={<Button color="inherit" variant="outlined" onClick={() => setDialog({ kind: 'approve', members: approvable })}>Aprobar y cifrar claves</Button>}
        >
          {plural(approvable.length, 'persona')} {approvable.length === 1 ? 'espera' : 'esperan'} a que compruebes su huella y le{approvable.length === 1 ? '' : 's'} cifres las claves.
        </Alert>
      )}
      <Loaded query={query}>
        {(members) => {
          const shown = members.filter((m) => matches(search, m.display_name, m.username));
          return (
            <>
              {members.length > 5 && <Stack direction="row" sx={{ mb: 2 }}><SearchField label="Buscar miembros" value={search} onChange={setSearch} /></Stack>}
              {shown.length === 0 && <StateView icon={SearchOffRounded} title="Nadie coincide" />}
              <Stack component="ul" sx={{ listStyle: 'none', p: 0, m: 0, gap: '2px' }}>
                {shown.map((m) => (
                  <Row key={m.user_id} member={m} envs={project.environments} admin={admin} onDialog={setDialog} />
                ))}
              </Stack>
            </>
          );
        }}
      </Loaded>
      {admin && <InvitationList project={project.id} />}
      {dialog?.kind === 'invite' && <InviteDialog project={project} onClose={close} />}
      {dialog?.kind === 'add' && <AddMemberDialog people={outside} onClose={close} />}
      {dialog?.kind === 'approve' && <ApproveDialog members={dialog.members} onClose={close} />}
      {dialog?.kind === 'access' && <AccessDialog member={dialog.member} role={dialog.role} onClose={close} />}
      {dialog?.kind === 'print' && <FingerprintDialog member={dialog.member} onClose={close} />}
      {dialog?.kind === 'revoke' && <RevokeDialog member={dialog.member} onClose={close} />}
    </>
  );
}

function Row({ member: m, envs, admin, onDialog }: { member: Member; envs: Environment[]; admin: boolean; onDialog: (d: Dialog) => void }) {
  const me = useUser();
  const self = m.user_id === me.id;
  const pending = pendingEnvs(m, envs);
  const allowed = m.role === 'admin' ? envs : envs.filter((e) => m.env_access.some((g) => g.environment_id === e.id));
  return (
    <Box
      component="li"
      sx={{
        display: 'grid', alignItems: 'center', gap: 2, p: 2, bgcolor: 'var(--md-sys-color-surface-container-low)', borderRadius: 'var(--md-sys-shape-corner-extra-small)',
        gridTemplateColumns: { xs: 'minmax(0, 1fr) auto', md: admin ? 'minmax(200px, 1.2fr) minmax(160px, 1fr) 170px 48px' : 'minmax(200px, 1.2fr) minmax(160px, 1fr) auto 48px' },
        '&:first-of-type': { borderTopLeftRadius: 16, borderTopRightRadius: 16 }, '&:last-of-type': { borderBottomLeftRadius: 16, borderBottomRightRadius: 16 },
      }}
    >
      <Stack direction="row" sx={{ gap: 2, alignItems: 'center', minWidth: 0 }}>
        <Avatar aria-hidden sx={{ bgcolor: 'var(--md-sys-color-tertiary-container)', color: 'var(--md-sys-color-on-tertiary-container)' }}>{m.display_name.charAt(0).toUpperCase()}</Avatar>
        <Box sx={{ minWidth: 0 }}>
          <Typography variant="subtitle1" component="h2" noWrap>{m.display_name}{self && ' (tú)'}</Typography>
          <Typography variant="body2" color="textSecondary" noWrap>{m.username}</Typography>
        </Box>
      </Stack>
      <Box sx={{ order: { xs: 5, md: 'initial' }, gridColumn: { xs: '1 / -1', md: 'auto' } }}>
        <KeyState member={m} pending={admin ? pending.length : 0} />
        {admin && (
          <Stack direction="row" sx={{ gap: 0.75, flexWrap: 'wrap', mt: 1 }}>
            {allowed.map((e) => <EnvTag key={e.id} env={{ ...e, protected: false }} />)}
            {allowed.length === 0 && <Typography variant="body2" color="textSecondary">Sin entornos asignados</Typography>}
          </Stack>
        )}
      </Box>
      <Box sx={{ order: { xs: 4, md: 'initial' } }}>
        {admin && !self ? (
          <TextField select size="small" fullWidth value={m.role} onChange={(e) => onDialog({ kind: 'access', member: m, role: e.target.value as ProjectRole })} slotProps={{ select: { SelectDisplayProps: { 'aria-label': `Rol de ${m.display_name}` } } }}>
            {roles.map((r) => <MenuItem key={r} value={r}>{roleNames[r]}</MenuItem>)}
          </TextField>
        ) : (
          <Typography>{roleNames[m.role]}</Typography>
        )}
      </Box>
      <Box sx={{ order: { xs: 3, md: 'initial' }, gridRow: { xs: 1, md: 'auto' }, gridColumn: { xs: 2, md: 'auto' } }}>
        <ActionsMenu
          label={`Acciones de ${m.display_name}`}
          actions={[
            admin && pending.some((e) => e.has_key) && { label: 'Aprobar y cifrar claves', icon: VerifiedUserRounded, onClick: () => onDialog({ kind: 'approve', members: [m] }) },
            admin && !self && { label: 'Configurar permisos por entorno', icon: TuneRounded, onClick: () => onDialog({ kind: 'access', member: m, role: m.role }) },
            { label: 'Ver huella pública', icon: FingerprintRounded, onClick: () => onDialog({ kind: 'print', member: m }) },
            admin && !self && { label: 'Revocar acceso', icon: PersonRemoveRounded, danger: true, onClick: () => onDialog({ kind: 'revoke', member: m }) },
          ]}
        />
      </Box>
    </Box>
  );
}

function KeyState({ member, pending }: { member: Member; pending: number }) {
  const { data: trust } = useTrust(member);
  if (trust === 'changed') return <Tag icon={GppBadRounded} tone="error">Su clave ha cambiado</Tag>;
  if (pending > 0) return <Tag icon={HourglassTopRounded} tone="warning">Pendiente de cifrado</Tag>;
  if (trust === 'self' || trust === 'verified') return <Tag icon={VerifiedUserRounded} tone="success">Verificada E2EE</Tag>;
  return <Tag icon={LockRounded}>Huella sin comprobar</Tag>;
}
