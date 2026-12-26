import AddRounded from '@mui/icons-material/AddRounded';
import CloseRounded from '@mui/icons-material/CloseRounded';
import PersonAddRounded from '@mui/icons-material/PersonAddRounded';
import PersonRemoveRounded from '@mui/icons-material/PersonRemoveRounded';
import ShieldRounded from '@mui/icons-material/ShieldRounded';
import WarningAmberRounded from '@mui/icons-material/WarningAmberRounded';
import { Alert, Button, FormControlLabel, MenuItem, Stack, Switch, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, TextField, Typography } from '@mui/material';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { api, messageOf } from '../../api/client';
import { useCurrentOrg, useOrg, useOrgId, useOrgMembers, useUser } from '../../api/hooks';
import type { Org, OrgMember, OrgRole } from '../../api/types';
import { day, plural } from '../../shared/lib/format';
import { IconAction, Loaded, PageHeader, Section, Tag } from '../../shared/ui/basics';
import { FormDialog, PasswordDialog, TypeToConfirm } from '../../shared/ui/dialogs';
import { orgRoleNames } from '../../shared/ui/roles';
import { notify, useUi } from '../../stores/ui';
import { InvitationList } from '../members/InvitationList';
import { InviteDialog } from '../members/InviteDialog';
import { NotFound } from '../../app/states';
import { QuorumSection } from './QuorumSection';

export default function OrganizationPage() {
  const org = useCurrentOrg();
  if (org?.role !== 'admin') return <NotFound />;
  return <Settings id={org.id} />;
}

function Settings({ id }: { id: string }) {
  const query = useOrg(id);
  return (
    <>
      <PageHeader title="Organización" />
      <Loaded query={query}>
        {(org) => (
          <>
            <General org={org} />
            <People />
            <Policies key={org.id} org={org} />
            <QuorumSection />
            <Danger org={org} />
          </>
        )}
      </Loaded>
    </>
  );
}

function useSaveOrg(org: Org, text: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (change: Partial<Org>) => {
      const { name, require_mfa, session_max_minutes, ip_allowlist } = { ...org, ...change };
      return api('PATCH', `/orgs/${org.id}`, { name, require_mfa, session_max_minutes, ip_allowlist });
    },
    onSuccess: async () => {
      await Promise.all([client.invalidateQueries({ queryKey: ['org', org.id] }), client.invalidateQueries({ queryKey: ['me'] })]);
      notify(text);
    },
    onError: (e) => notify(messageOf(e), 'error'),
  });
}

function General({ org }: { org: Org }) {
  const [name, setName] = useState(org.name);
  const save = useSaveOrg(org, 'Nombre guardado.');
  return (
    <Section title="Datos generales">
      <Stack component="form" onSubmit={(e) => { e.preventDefault(); save.mutate({ name: name.trim() }); }} sx={{ gap: 2, width: '100%', maxWidth: 480, alignItems: 'flex-start' }}>
        <TextField label="Nombre de la organización" fullWidth value={name} onChange={(e) => setName(e.target.value)} slotProps={{ htmlInput: { maxLength: 128 } }} />
        <Button type="submit" variant="contained" disabled={!name.trim() || name.trim() === org.name} loading={save.isPending} loadingPosition="start">Guardar</Button>
      </Stack>
    </Section>
  );
}

// -------------------------------------------------------------------- Equipo

function People() {
  const org = useOrgId();
  const me = useUser();
  const client = useQueryClient();
  const query = useOrgMembers(org);
  const [inviting, setInviting] = useState(false);
  const [removing, setRemoving] = useState<OrgMember | null>(null);
  const refresh = () => client.invalidateQueries({ queryKey: ['org-members', org] });
  const role = useMutation({
    mutationFn: ({ id, value }: { id: string; value: OrgRole }) => api('PATCH', `/orgs/${org}/members/${id}`, { role: value }),
    onSuccess: () => notify('Rol actualizado.'),
    onError: (e) => notify(messageOf(e), 'error'),
    onSettled: refresh,
  });
  return (
    <Section title="Personas" description="Quien administra la organización gestiona sus proyectos, pero solo lee los secretos de los entornos cuya clave le hayan aprobado.">
      <Loaded query={query}>
        {(people) => (
          <TableContainer>
            <Table aria-label="Personas de la organización">
              <TableHead><TableRow><TableCell>Persona</TableCell><TableCell>Segundo factor</TableCell><TableCell>Rol</TableCell><TableCell /></TableRow></TableHead>
              <TableBody>
                {people.map((p) => {
                  const self = p.user_id === me.id;
                  return (
                    <TableRow key={p.user_id}>
                      <TableCell>
                        <Typography variant="subtitle2">{p.display_name}{self && ' (tú)'}</Typography>
                        <Typography variant="body2" color="textSecondary">{p.username}, desde el {day(p.created_at)}</Typography>
                      </TableCell>
                      <TableCell>{p.has_mfa ? <Tag icon={ShieldRounded} tone="success">Activo</Tag> : <Tag icon={WarningAmberRounded} tone="warning">Sin activar</Tag>}</TableCell>
                      <TableCell>
                        <TextField select size="small" value={p.role} disabled={role.isPending} onChange={(e) => role.mutate({ id: p.user_id, value: e.target.value as OrgRole })} slotProps={{ select: { SelectDisplayProps: { 'aria-label': `Rol de ${p.display_name}` } } }} sx={{ minWidth: 180 }}>
                          <MenuItem value="member">{orgRoleNames.member}</MenuItem>
                          <MenuItem value="admin">{orgRoleNames.admin}</MenuItem>
                        </TextField>
                      </TableCell>
                      <TableCell align="right">{!self && <IconAction label={`Expulsar a ${p.display_name}`} icon={PersonRemoveRounded} onClick={() => setRemoving(p)} />}</TableCell>
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
          </TableContainer>
        )}
      </Loaded>
      <Button variant="contained" color="secondary" startIcon={<PersonAddRounded />} onClick={() => setInviting(true)}>Invitar a la organización</Button>
      <InvitationList />
      {inviting && <InviteDialog onClose={() => setInviting(false)} />}
      {removing && <RemoveDialog person={removing} onClose={() => setRemoving(null)} />}
    </Section>
  );
}

function RemoveDialog({ person, onClose }: { person: OrgMember; onClose: () => void }) {
  const org = useOrgId();
  const client = useQueryClient();
  const submit = async () => {
    const { rotation_required: envs } = await api<{ rotation_required: string[] | null }>('DELETE', `/orgs/${org}/members/${person.user_id}`);
    await client.invalidateQueries();
    onClose();
    notify(envs?.length ? `${person.display_name} ya no tiene acceso. Rota ${plural(envs.length, 'entorno')}: lo verás en los avisos.` : `${person.display_name} ya no tiene acceso.`);
  };
  return (
    <FormDialog title={`¿Expulsar a ${person.display_name}?`} submit="Expulsar" danger onClose={onClose} onSubmit={submit}>
      <Typography>Pierde el acceso a todos los proyectos al instante. También se anulan los Service Tokens que creó y las invitaciones que envió.</Typography>
      <Alert severity="warning">Pudo guardar las claves que ya tenía. Los entornos afectados quedarán marcados para que alguien con acceso los rote.</Alert>
    </FormDialog>
  );
}

// ------------------------------------------------------------------ Políticas

const durations = [
  { minutes: 60, name: '1 hora' },
  { minutes: 480, name: '8 horas' },
  { minutes: 1440, name: '1 día' },
  { minutes: 10_080, name: '7 días' },
  { minutes: 43_200, name: '30 días' },
];

function Policies({ org }: { org: Org }) {
  const [mfa, setMfa] = useState(org.require_mfa);
  const [minutes, setMinutes] = useState(org.session_max_minutes);
  const [ips, setIps] = useState(org.ip_allowlist);
  const [ip, setIp] = useState('');
  const save = useSaveOrg(org, 'Políticas guardadas.');
  const add = () => {
    const v = ip.trim();
    if (v && !ips.includes(v)) setIps([...ips, v]);
    setIp('');
  };
  const options = durations.some((d) => d.minutes === org.session_max_minutes) ? durations : [{ minutes: org.session_max_minutes, name: plural(org.session_max_minutes, 'minuto') }, ...durations];
  const changed = mfa !== org.require_mfa || minutes !== org.session_max_minutes || ips.join() !== org.ip_allowlist.join();
  return (
    <Section title="Políticas de seguridad" description="Se aplican a todas las personas y a todas sus sesiones, también a las ya abiertas.">
      <Stack component="form" onSubmit={(e) => { e.preventDefault(); save.mutate({ require_mfa: mfa, session_max_minutes: minutes, ip_allowlist: ips }); }} sx={{ gap: 2.5, width: '100%', maxWidth: 520, alignItems: 'flex-start' }}>
        <FormControlLabel sx={{ m: 0, gap: 1.5 }} control={<Switch checked={mfa} onChange={(_, v) => setMfa(v)} />} label="Exigir segundo factor a todos los miembros" />
        <TextField select label="Duración máxima de la sesión" fullWidth value={minutes} onChange={(e) => setMinutes(Number(e.target.value))}>
          {options.map((d) => <MenuItem key={d.minutes} value={d.minutes}>{d.name}</MenuItem>)}
        </TextField>
        <Stack sx={{ gap: 1, width: '100%' }}>
          <Stack direction="row" sx={{ gap: 1, alignItems: 'flex-start' }}>
            <TextField
              label="Permitir solo estas IP" placeholder="203.0.113.0/24" fullWidth value={ip} onChange={(e) => setIp(e.target.value)} helperText={`Vacío admite cualquiera. Tu IP ahora es ${org.your_ip}.`}
              onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); add(); } }}
            />
            <Button variant="outlined" startIcon={<AddRounded />} onClick={add} disabled={!ip.trim()} sx={{ mt: 1, flex: 'none' }}>Añadir IP</Button>
          </Stack>
          {ips.map((v) => (
            <Stack key={v} direction="row" sx={{ alignItems: 'center', gap: 1 }}>
              <Typography variant="mono" sx={{ flex: 1 }}>{v}</Typography>
              <IconAction label={`Eliminar ${v}`} icon={CloseRounded} onClick={() => setIps(ips.filter((x) => x !== v))} />
            </Stack>
          ))}
        </Stack>
        <Button type="submit" variant="contained" disabled={!changed} loading={save.isPending} loadingPosition="start">Guardar políticas</Button>
      </Stack>
    </Section>
  );
}

// ------------------------------------------------------------ Zona de peligro

function Danger({ org }: { org: Org }) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const setOrg = useUi((s) => s.setOrg);
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState('');
  return (
    <Section title="Zona de peligro" description="Elimina la organización con todos sus proyectos, secretos y claves. La auditoría se conserva en la base de datos.">
      <Button variant="outlined" color="error" onClick={() => setOpen(true)}>Eliminar organización</Button>
      {open && (
        <PasswordDialog
          title={`¿Eliminar ${org.name}?`} submit="Eliminar organización" danger onClose={() => setOpen(false)}
          onConfirm={async (own) => {
            if (typed !== org.name) throw new Error('El nombre no coincide.');
            await api('POST', `/orgs/${org.id}/delete`, { confirm: typed, auth_secret: own.authSecret });
            setOrg(null);
            await navigate('/projects');
            await client.invalidateQueries();
            notify('Organización eliminada.');
          }}
        >
          <Alert severity="error">No se puede deshacer. Todo el equipo perderá sus secretos y los Service Tokens dejarán de funcionar.</Alert>
          <TypeToConfirm what="el nombre" expected={org.name} value={typed} onChange={setTyped} />
        </PasswordDialog>
      )}
    </Section>
  );
}
