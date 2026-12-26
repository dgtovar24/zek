import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, Stack, TextField, Typography } from '@mui/material';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api } from '../../api/client';
import { useCurrentOrg, useOrgId, useUser } from '../../api/hooks';
import type { OrgRole, Project } from '../../api/types';
import { publicKeys } from '../../api/vault';
import { fingerprint } from '../../crypto';
import { dateTime } from '../../shared/lib/format';
import { CodeBlock } from '../../shared/ui/basics';
import { FormDialog } from '../../shared/ui/dialogs';
import { Qr } from '../../shared/ui/Qr';
import { orgRoleNames } from '../../shared/ui/roles';
import { normalizeUsername, usernamePattern } from '../auth/session';
import { type Access, AccessEditor, grantsOf } from './EnvAccess';

const lifetimes = [
  { hours: 24, name: '24 horas' },
  { hours: 72, name: '3 días' },
  { hours: 168, name: '7 días' },
];

interface Sent {
  username: string;
  link: string;
  expires: string;
}

export function InviteDialog({ project, onClose }: { project?: Project; onClose: () => void }) {
  const org = useOrgId();
  const me = useUser();
  const isOrgAdmin = useCurrentOrg()?.role === 'admin';
  const client = useQueryClient();
  const [username, setUsername] = useState('');
  const [orgRole, setOrgRole] = useState<OrgRole>('member');
  const [hours, setHours] = useState(72);
  const [access, setAccess] = useState<Access>({ role: 'developer', grants: [] });
  const [sent, setSent] = useState<Sent>();
  const name = normalizeUsername(username);
  const bad = name !== '' && !usernamePattern.test(name);

  const submit = async () => {
    const r = await api<{ token: string; expires_at: string }>('POST', `/orgs/${org}/invitations`, {
      username: name, org_role: orgRole, expires_in_hours: hours, ...(project && { project_id: project.id, project_role: access.role }), env_access: project ? grantsOf(access) : [],
    });
    // La huella va tras «#»: el navegador no la envía, así que el servidor no puede cambiarla.
    const print = (await fingerprint(publicKeys(me), me.username)).replaceAll(' ', '');
    setSent({ username: name, link: `${location.origin}/invite/${r.token}#${print}`, expires: r.expires_at });
    await client.invalidateQueries({ queryKey: ['invitations', org] });
  };

  if (sent) {
    return (
      <Dialog open aria-labelledby="sent-title" maxWidth="sm">
        <DialogTitle id="sent-title">Entrega este enlace a {sent.username}</DialogTitle>
        <DialogContent>
          <Stack sx={{ gap: 2 }}>
            <Alert severity="warning">Zek no envía correos y el enlace solo se muestra ahora. Mándalo por un canal cifrado, como Signal, o deja que lo escanee en persona.</Alert>
            <Qr text={sent.link} label="Código QR con el enlace de invitación" />
            <CodeBlock label="Enlace de invitación" code={sent.link} />
            <Typography variant="body2" color="textSecondary">Sirve una sola vez y caduca el {dateTime(sent.expires)}. Cuando lo acepte, tendrás que aprobar su clave para que pueda leer secretos.</Typography>
          </Stack>
        </DialogContent>
        <DialogActions><Button variant="contained" onClick={onClose}>Ya lo he entregado</Button></DialogActions>
      </Dialog>
    );
  }
  return (
    <FormDialog title={project ? `Invitar a ${project.name}` : 'Invitar a la organización'} submit="Crear invitación" disabled={!name || bad} onClose={onClose} onSubmit={submit}>
      <TextField label="Nombre de usuario" required autoFocus fullWidth value={username} onChange={(e) => setUsername(e.target.value)} error={bad} helperText={bad ? 'Al menos 3 caracteres: minúsculas, números, puntos, guiones o @.' : 'El que usa en Zek, o el que tendrá al registrarse.'} slotProps={{ htmlInput: { autoCapitalize: 'off', spellCheck: false, autoComplete: 'off' } }} />
      {project && <AccessEditor envs={project.environments} value={access} onChange={setAccess} />}
      {isOrgAdmin && (
        <TextField select fullWidth label="Rol en la organización" value={orgRole} onChange={(e) => setOrgRole(e.target.value as OrgRole)} helperText={orgRole === 'admin' ? 'Podrá gestionar la organización y todos sus proyectos.' : 'Solo verá los proyectos en los que participe.'}>
          <MenuItem value="member">{orgRoleNames.member}</MenuItem>
          <MenuItem value="admin">{orgRoleNames.admin}</MenuItem>
        </TextField>
      )}
      <TextField select fullWidth label="Caduca en" value={hours} onChange={(e) => setHours(Number(e.target.value))}>
        {lifetimes.map((l) => <MenuItem key={l.hours} value={l.hours}>{l.name}</MenuItem>)}
      </TextField>
    </FormDialog>
  );
}
