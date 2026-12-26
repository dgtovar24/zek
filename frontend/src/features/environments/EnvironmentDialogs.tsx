import { Alert, Button, Checkbox, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, MenuItem, TextField, Typography } from '@mui/material';
import { useState } from 'react';
import { api } from '../../api/client';
import { useMembers, useOrgId, useRefreshProject } from '../../api/hooks';
import type { Environment } from '../../api/types';
import { prepareEnvironment, prepareRotation } from '../../api/vault';
import { slugify } from '../../shared/lib/files';
import { plural } from '../../shared/lib/format';
import { FormDialog, TypeToConfirm } from '../../shared/ui/dialogs';
import { type Confirmations, ConfirmProtected, isConfirmed } from '../../shared/ui/env';
import { ExposedList } from '../../shared/ui/ExposedList';
import { notify } from '../../stores/ui';
import { useProjectContext } from '../projects/ProjectLayout';
import { plan, type Policy } from '../secrets/logic';
import { useWriter } from '../secrets/useWriter';

const slugRe = /^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$/;

function useApi() {
  const org = useOrgId();
  const project = useProjectContext();
  const base = `/orgs/${org}/projects/${project.id}/environments`;
  return { org, project, base, refresh: useRefreshProject(org, project.id) };
}

export function EnvironmentDialog({ env, onClose }: { env?: Environment; onClose: () => void }) {
  const { org, project, base, refresh } = useApi();
  const [name, setName] = useState(env?.name ?? '');
  const [slug, setSlug] = useState(env?.slug);
  const [locked, setLocked] = useState(env?.protected ?? false);
  const [confirm, setConfirm] = useState<Confirmations>({});
  const id = slug ?? slugify(name);
  const taken = project.environments.some((e) => e.slug === id && e.id !== env?.id);
  const bad = id !== '' && !slugRe.test(id);
  const envs = env ? [env] : [];

  const submit = async () => {
    const draft = { name: name.trim(), slug: id, protected: locked };
    if (env) await api('PATCH', `${base}/${env.id}`, { ...draft, confirm: env.protected ? env.slug : '' });
    else await api('POST', base, await prepareEnvironment(org, project.id, draft));
    await refresh();
    onClose();
    notify(env ? 'Entorno actualizado.' : `Entorno ${draft.name} creado con su propia clave.`);
  };
  return (
    <FormDialog title={env ? `Editar ${env.name}` : 'Nuevo entorno'} submit="Guardar" onClose={onClose} onSubmit={submit} disabled={!name.trim() || !id || bad || taken || !isConfirmed(envs, confirm)}>
      <TextField label="Nombre" required autoFocus fullWidth value={name} onChange={(e) => setName(e.target.value)} slotProps={{ htmlInput: { maxLength: 64 } }} />
      <TextField
        label="Identificador para la CLI" required fullWidth value={id} onChange={(e) => setSlug(e.target.value.toLowerCase())} error={taken || bad}
        helperText={taken ? 'Ya hay un entorno con este identificador.' : bad ? 'Solo minúsculas, números y guiones, hasta 32 caracteres.' : `Se usa así: zek run --env ${id || 'dev'}`}
        slotProps={{ htmlInput: { spellCheck: false, autoCapitalize: 'off', maxLength: 32 } }}
      />
      {env && id !== env.slug && <Alert severity="warning">Quien use <strong>--env {env.slug}</strong> en sus comandos tendrá que cambiarlo.</Alert>}
      {!env && <FormControlLabel control={<Checkbox checked={locked} onChange={(_, v) => setLocked(v)} />} label="Pedir confirmación extra para editar o borrar" />}
      <ConfirmProtected envs={envs} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}

/** Quitar la protección es un cambio en un entorno protegido: también se confirma. */
export function UnprotectDialog({ env, onClose }: { env: Environment; onClose: () => void }) {
  const { base, refresh } = useApi();
  const [typed, setTyped] = useState('');
  const submit = async () => {
    await api('PATCH', `${base}/${env.id}`, { name: env.name, slug: env.slug, protected: false, confirm: typed });
    await refresh();
    onClose();
    notify(`${env.name} ya no pide confirmación.`);
  };
  return (
    <FormDialog title={`¿Quitar la protección de ${env.name}?`} submit="Quitar protección" disabled={typed !== env.slug} onClose={onClose} onSubmit={submit}>
      <Typography>Cualquiera con permiso de escritura podrá cambiar o borrar sus secretos sin confirmarlo.</Typography>
      <TypeToConfirm what="el identificador" expected={env.slug} value={typed} onChange={setTyped} />
    </FormDialog>
  );
}

export function DeleteEnvironmentDialog({ env, onClose }: { env: Environment; onClose: () => void }) {
  const { base, refresh } = useApi();
  const [typed, setTyped] = useState('');
  const submit = async () => {
    await api('POST', `${base}/${env.id}/delete`, { confirm: typed });
    await refresh();
    onClose();
    notify(`Entorno ${env.name} eliminado.`);
  };
  return (
    <FormDialog title={`¿Eliminar ${env.name}?`} submit="Eliminar entorno" danger disabled={typed !== env.slug} onClose={onClose} onSubmit={submit}>
      <Alert severity="error">No se puede deshacer. Se borran {plural(env.secrets, 'secreto')}, su historial y sus Service Tokens.</Alert>
      <TypeToConfirm what="el identificador" expected={env.slug} value={typed} onChange={setTyped} />
    </FormDialog>
  );
}

export function CloneDialog({ env, onClose }: { env: Environment; onClose: () => void }) {
  const { project } = useApi();
  const { open, apply } = useWriter();
  const sources = project.environments.filter((e) => e.id !== env.id && e.has_key);
  const [from, setFrom] = useState(sources[0]?.id ?? '');
  const [policy, setPolicy] = useState<Policy>('skip');
  const [confirm, setConfirm] = useState<Confirmations>({});
  const source = sources.find((e) => e.id === from);
  const submit = async () => {
    if (!source) return;
    const { secrets } = await open(source);
    const n = await apply([env], (o) => plan(o.secrets, secrets, policy));
    onClose();
    notify(n ? `${plural(n, 'secreto')} de ${source.name} en ${env.name}, cifrados con su propia clave.` : 'No había nada que copiar.');
  };
  return (
    <FormDialog title={`Clonar secretos en ${env.name}`} submit="Cifrar y clonar" disabled={!source || !isConfirmed([env], confirm)} onClose={onClose} onSubmit={submit}>
      <TextField select label="Copiar desde" value={from} onChange={(e) => setFrom(e.target.value)} fullWidth>
        {sources.map((e) => <MenuItem key={e.id} value={e.id}>{e.name} ({plural(e.secrets, 'secreto')})</MenuItem>)}
      </TextField>
      <TextField select label="Si una clave ya existe" value={policy} onChange={(e) => setPolicy(e.target.value as Policy)} fullWidth>
        <MenuItem value="skip">Omitir existentes</MenuItem>
        <MenuItem value="overwrite">Sobrescribir existentes</MenuItem>
      </TextField>
      <ConfirmProtected envs={[env]} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}

export function RotateDialog({ env, onClose }: { env: Environment; onClose: () => void }) {
  const { org, project, base, refresh } = useApi();
  const members = useMembers(org, project.id);
  const [confirm, setConfirm] = useState<Confirmations>({});
  const [exposed, setExposed] = useState<string[] | null>(null);
  const submit = async () => {
    const { payload, exposed: keys } = await prepareRotation(org, project.id, env.id, members.data ?? []);
    await api('POST', `${base}/${env.id}/rotation`, payload);
    await refresh();
    notify(`${env.name} tiene una clave nueva.`);
    if (env.rotation_required) setExposed(keys);
    else onClose();
  };
  if (exposed) {
    return (
      <Dialog open onClose={onClose} aria-labelledby="exposed-title">
        <DialogTitle id="exposed-title">Secretos que conviene cambiar</DialogTitle>
        <DialogContent><ExposedList groups={[{ env: env.name, keys: exposed }]} /></DialogContent>
        <DialogActions><Button variant="contained" onClick={onClose}>Entendido</Button></DialogActions>
      </Dialog>
    );
  }
  return (
    <FormDialog title={`¿Rotar la clave de ${env.name}?`} submit="Rotar clave" disabled={!members.data || !isConfirmed([env], confirm)} onClose={onClose} onSubmit={submit}>
      <Typography>Este navegador generará una clave nueva y volverá a cifrar con ella {plural(env.secrets, 'secreto')}, con todo su historial. El equipo conserva el acceso.</Typography>
      <Alert severity="warning">Los Service Tokens de {env.name} dejarán de funcionar. Tendrás que generar otros y actualizarlos donde se usen.</Alert>
      <ConfirmProtected envs={[env]} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}
