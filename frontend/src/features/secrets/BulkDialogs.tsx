import { Alert, Autocomplete, Checkbox, FormControlLabel, List, ListItem, ListItemText, MenuItem, TextField, Typography } from '@mui/material';
import { useState } from 'react';
import type { Environment } from '../../api/types';
import type { Secret } from '../../api/vault';
import { formatEnv } from '../../shared/lib/dotenv';
import { saveText, slugify } from '../../shared/lib/files';
import { plural } from '../../shared/lib/format';
import { FormDialog } from '../../shared/ui/dialogs';
import { type Confirmations, ConfirmProtected, isConfirmed } from '../../shared/ui/env';
import { notify } from '../../stores/ui';
import { useProjectContext } from '../projects/ProjectLayout';
import { plan, type Policy } from './logic';
import { useWriter } from './useWriter';

interface Props {
  env: Environment;
  secrets: Secret[];
  onClose: () => void;
  onDone?: () => void;
}

function Names({ secrets }: { secrets: Secret[] }) {
  return (
    <List dense disablePadding sx={{ maxHeight: 200, overflowY: 'auto' }}>
      {secrets.map((s) => <ListItem key={s.id} disableGutters><ListItemText primary={s.key} slotProps={{ primary: { variant: 'mono' } }} /></ListItem>)}
    </List>
  );
}

export function DeleteSecretsDialog({ env, secrets, onClose, onDone }: Props) {
  const { apply } = useWriter();
  const [confirm, setConfirm] = useState<Confirmations>({});
  const submit = async () => {
    const ids = new Set(secrets.map((s) => s.id));
    const n = await apply([env], (o) => ({ remove: o.secrets.filter((s) => ids.has(s.id)).map((s) => s.id) }));
    onDone?.();
    onClose();
    notify(`${plural(n, 'secreto eliminado', 'secretos eliminados')}.`);
  };
  return (
    <FormDialog title={secrets.length === 1 ? `¿Eliminar ${secrets[0]?.key ?? ''}?` : `¿Eliminar ${secrets.length} secretos?`} submit="Eliminar" danger disabled={!isConfirmed([env], confirm)} onClose={onClose} onSubmit={submit}>
      <Alert severity="error">No se puede deshacer: también se borra su historial en {env.name}.</Alert>
      {secrets.length > 1 && <Names secrets={secrets} />}
      <ConfirmProtected envs={[env]} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}

export function TagSecretsDialog({ env, secrets, tags, onClose, onDone }: Props & { tags: string[] }) {
  const { apply } = useWriter();
  const [tag, setTag] = useState('');
  const [confirm, setConfirm] = useState<Confirmations>({});
  const name = tag.trim();
  const submit = async () => {
    const ids = new Set(secrets.map((s) => s.id));
    const n = await apply([env], (o) => plan(o.secrets, o.secrets.filter((s) => ids.has(s.id)).map((s) => ({ ...s, tags: [...new Set([...s.tags, name])] }))));
    onDone?.();
    onClose();
    notify(`Etiqueta «${name}» añadida a ${plural(n, 'secreto')}.`);
  };
  return (
    <FormDialog title={`Etiquetar ${plural(secrets.length, 'secreto')}`} submit="Añadir etiqueta" disabled={!name || name.length > 40 || !isConfirmed([env], confirm)} onClose={onClose} onSubmit={submit}>
      <Autocomplete freeSolo options={tags} inputValue={tag} onInputChange={(_, v) => setTag(v)} renderInput={(p) => <TextField {...p} label="Etiqueta" autoFocus helperText="Las etiquetas se cifran con el secreto." />} />
      <ConfirmProtected envs={[env]} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}

export function CopySecretsDialog({ env, secrets, onClose, onDone }: Props) {
  const project = useProjectContext();
  const { apply } = useWriter();
  const others = project.environments.filter((e) => e.id !== env.id && e.can_write && e.has_key);
  const [target, setTarget] = useState(others[0]?.id ?? '');
  const [policy, setPolicy] = useState<Policy>('skip');
  const [confirm, setConfirm] = useState<Confirmations>({});
  const to = others.filter((e) => e.id === target);
  const submit = async () => {
    const n = await apply(to, (o) => plan(o.secrets, secrets, policy));
    onDone?.();
    onClose();
    notify(n ? `${plural(n, 'secreto')} en ${to[0]?.name ?? ''}, cifrados con su propia clave.` : 'No había nada que copiar.');
  };
  return (
    <FormDialog title={`Copiar ${plural(secrets.length, 'secreto')} a otro entorno`} submit="Cifrar y copiar" disabled={!target || !isConfirmed(to, confirm)} onClose={onClose} onSubmit={submit}>
      {others.length === 0 ? (
        <Alert severity="info">No hay otro entorno en el que puedas escribir.</Alert>
      ) : (
        <>
          <TextField select label="Entorno de destino" value={target} onChange={(e) => setTarget(e.target.value)} fullWidth>
            {others.map((e) => <MenuItem key={e.id} value={e.id}>{e.name}</MenuItem>)}
          </TextField>
          <TextField select label="Si una clave ya existe" value={policy} onChange={(e) => setPolicy(e.target.value as Policy)} fullWidth>
            <MenuItem value="skip">Omitir existentes</MenuItem>
            <MenuItem value="overwrite">Sobrescribir existentes</MenuItem>
          </TextField>
          <ConfirmProtected envs={to} value={confirm} onChange={setConfirm} />
        </>
      )}
    </FormDialog>
  );
}

export function ExportDialog({ env, secrets, onClose }: Props) {
  const project = useProjectContext();
  const [understood, setUnderstood] = useState(false);
  const submit = () => {
    saveText(formatEnv(secrets), `${slugify(project.name) || 'zek'}.${env.slug}.env`);
    onClose();
    notify('Archivo descargado sin cifrar. Bórralo cuando termines.');
    return Promise.resolve();
  };
  return (
    <FormDialog title={`Exportar ${env.name} sin cifrar`} submit="Descargar .env" disabled={!understood} onClose={onClose} onSubmit={submit}>
      <Alert severity="warning">El archivo tendrá {plural(secrets.length, 'secreto')} en texto plano. Zek ya no podrá protegerlos: cualquiera que lo abra podrá leerlos.</Alert>
      <Typography>Para ejecutar una aplicación no hace falta exportar: <Typography component="code" variant="mono">zek run</Typography> le pasa los secretos sin escribirlos en disco.</Typography>
      <FormControlLabel control={<Checkbox checked={understood} onChange={(_, v) => setUnderstood(v)} />} label="Entiendo que el archivo no irá cifrado" />
    </FormDialog>
  );
}
