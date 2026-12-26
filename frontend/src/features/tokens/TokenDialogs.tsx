import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, MenuItem, Stack, TextField, Typography } from '@mui/material';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api } from '../../api/client';
import { useOrgId } from '../../api/hooks';
import type { ServiceToken } from '../../api/types';
import { createServiceToken } from '../../api/vault';
import { useCopySecret } from '../../shared/hooks/useClipboard';
import { FormDialog } from '../../shared/ui/dialogs';
import { type Confirmations, ConfirmProtected, isConfirmed } from '../../shared/ui/env';
import { notify } from '../../stores/ui';
import { useProjectContext } from '../projects/ProjectLayout';

const lifetimes = [
  { days: 7, name: '7 días' },
  { days: 30, name: '30 días' },
  { days: 90, name: '90 días' },
  { days: 365, name: '1 año' },
];

export function CreateTokenDialog({ onClose }: { onClose: () => void }) {
  const org = useOrgId();
  const project = useProjectContext();
  const client = useQueryClient();
  const envs = project.environments.filter((e) => e.has_key);
  const [name, setName] = useState('');
  const [envId, setEnvId] = useState(envs[0]?.id ?? '');
  const [write, setWrite] = useState(false);
  const [days, setDays] = useState(90);
  const [ips, setIps] = useState('');
  const [confirm, setConfirm] = useState<Confirmations>({});
  const [token, setToken] = useState<string>();
  const target = envs.filter((e) => e.id === envId);

  const submit = async () => {
    setToken(await createServiceToken(org, project.id, { name: name.trim(), environment_id: envId, can_write: write, expires_in_days: days, ip_allowlist: ips.split(/[\s,]+/).filter(Boolean) }));
    await client.invalidateQueries({ queryKey: ['tokens', org, project.id] });
  };
  if (token) return <TokenOnce token={token} onClose={onClose} />;
  return (
    <FormDialog title="Nuevo Service Token" submit="Generar token" disabled={!name.trim() || !envId || !isConfirmed(target, confirm)} onClose={onClose} onSubmit={submit}>
      <TextField label="Nombre" placeholder="GitHub Actions Prod" required autoFocus fullWidth value={name} onChange={(e) => setName(e.target.value)} helperText="Para reconocerlo en la auditoría. No se cifra." slotProps={{ htmlInput: { maxLength: 64 } }} />
      <TextField select label="Entorno" fullWidth value={envId} onChange={(e) => setEnvId(e.target.value)} helperText="El token solo podrá descifrar este entorno.">
        {envs.map((e) => <MenuItem key={e.id} value={e.id}>{e.name}</MenuItem>)}
      </TextField>
      <TextField select label="Permisos" fullWidth value={write ? 'write' : 'read'} onChange={(e) => setWrite(e.target.value === 'write')}>
        <MenuItem value="read">Solo lectura</MenuItem>
        <MenuItem value="write">Lectura y escritura</MenuItem>
      </TextField>
      <TextField select label="Caduca en" fullWidth value={days} onChange={(e) => setDays(Number(e.target.value))}>
        {lifetimes.map((l) => <MenuItem key={l.days} value={l.days}>{l.name}</MenuItem>)}
      </TextField>
      <TextField label="Limitar a estas IP (opcional)" placeholder="203.0.113.10, 198.51.100.0/24" fullWidth value={ips} onChange={(e) => setIps(e.target.value)} helperText="Direcciones o rangos CIDR separados por comas." slotProps={{ htmlInput: { spellCheck: false } }} />
      <ConfirmProtected envs={target} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}

/** Única vez que el token existe fuera del sistema que lo va a usar. */
function TokenOnce({ token, onClose }: { token: string; onClose: () => void }) {
  const copy = useCopySecret();
  return (
    <Dialog open aria-labelledby="token-title">
      <DialogTitle id="token-title">Copia el token ahora</DialogTitle>
      <DialogContent>
        <Stack sx={{ gap: 2 }}>
          <Alert severity="warning">No volverá a mostrarse: Zek no guarda la parte que descifra. Si lo pierdes, genera otro.</Alert>
          <Typography component="output" variant="mono" data-testid="token" sx={{ p: 2, borderRadius: 'var(--md-sys-shape-corner-large)', bgcolor: 'var(--md-sys-color-surface-container-highest)', overflowWrap: 'anywhere' }}>{token}</Typography>
          <Typography variant="body2" color="textSecondary">Guárdalo como secreto de tu CI/CD con el nombre <Typography component="code" variant="mono">ZEK_TOKEN</Typography>. Nunca lo escribas en el repositorio.</Typography>
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Entendido, cerrar</Button>
        <Button variant="contained" onClick={() => void copy(token, 'Token')}>Copiar token</Button>
      </DialogActions>
    </Dialog>
  );
}

export function RevokeTokenDialog({ token, onClose }: { token: ServiceToken; onClose: () => void }) {
  const org = useOrgId();
  const project = useProjectContext();
  const client = useQueryClient();
  const submit = async () => {
    await api('DELETE', `/orgs/${org}/projects/${project.id}/tokens/${token.id}`);
    await client.invalidateQueries({ queryKey: ['tokens', org, project.id] });
    onClose();
    notify(`${token.name} ya no funciona.`);
  };
  return (
    <FormDialog title={`¿Revocar ${token.name}?`} submit="Revocar token" danger onClose={onClose} onSubmit={submit}>
      <Typography>Lo que use este token dejará de recibir secretos al instante. No se puede deshacer.</Typography>
      <Typography color="textSecondary">Si crees que se ha filtrado, rota también la clave del entorno y cambia sus valores en cada proveedor.</Typography>
    </FormDialog>
  );
}
