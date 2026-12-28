import GppBadRounded from '@mui/icons-material/GppBadRounded';
import { Alert, Autocomplete, Button, Checkbox, Dialog, DialogActions, DialogContent, DialogTitle, FormControlLabel, Stack, TextField, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api, messageOf } from '../../api/client';
import { useMembers, useOrgId, useOrgMembers, useRefreshProject, useTrust, useUser } from '../../api/hooks';
import type { Environment, Member, OrgMember, Person, ProjectRole } from '../../api/types';
import { approveMember, asSigner, pendingEnvs, pinPeople, prepareRotation, publicKeys, type Rotated } from '../../api/vault';
import { fingerprint } from '../../crypto';
import { Fingerprint } from '../../shared/ui/basics';
import { FormDialog } from '../../shared/ui/dialogs';
import { ExposedList } from '../../shared/ui/ExposedList';
import { notify } from '../../stores/ui';
import { useProjectContext } from '../projects/ProjectLayout';
import { type Access, AccessEditor, grantsOf } from './EnvAccess';

const useFingerprint = (p: Person) => useQuery({ queryKey: ['fingerprint', p.username, p.enc_public_key, p.sign_public_key], queryFn: () => fingerprint(publicKeys(p), p.username), staleTime: Infinity }).data;

const names = (envs: Environment[]) => new Intl.ListFormat('es').format(envs.map((e) => e.name));

// ----------------------------------------------------------------- Aprobación

/** Aprueba de una en una: cada persona tiene su propia huella que comprobar. */
export function ApproveDialog({ members, onClose }: { members: Member[]; onClose: () => void }) {
  const [at, setAt] = useState(0);
  const m = members[at];
  if (!m) return null;
  return <ApproveOne key={m.user_id} member={m} step={members.length > 1 ? ` (${at + 1} de ${members.length})` : ''} onClose={onClose} onNext={() => (at + 1 < members.length ? setAt(at + 1) : onClose())} />;
}

function ApproveOne({ member: m, step, onClose, onNext }: { member: Member; step: string; onClose: () => void; onNext: () => void }) {
  const org = useOrgId();
  const project = useProjectContext();
  const refresh = useRefreshProject(org, project.id);
  const print = useFingerprint(m);
  const trust = useTrust(m).data;
  const [checked, setChecked] = useState(false);
  const pending = pendingEnvs(m, project.environments);
  const mine = pending.filter((e) => e.has_key);
  const others = pending.filter((e) => !e.has_key);
  const submit = async () => {
    await approveMember(org, project.id, m, mine, checked);
    await refresh();
    notify(`${m.display_name} ya puede leer ${names(mine)}.`);
    onNext();
  };
  return (
    <FormDialog title={`Aprobar a ${m.display_name}${step}`} submit="Aprobar y cifrar claves" disabled={!print || !trust || trust === 'changed' || mine.length === 0} onClose={onClose} onSubmit={submit}>
      {trust === 'changed' ? <KeyChanged name={m.username} /> : (
        <>
          <Typography>Este navegador cifrará para {m.username} {mine.length === 1 ? 'la clave' : 'las claves'} de {names(mine) || 'ningún entorno'}. Antes, comprueba que su huella es esta:</Typography>
          {print && <Fingerprint value={print} />}
          {trust === 'verified' ? <Alert severity="success">Ya comprobaste esta huella.</Alert> : (
            <>
              <FormControlLabel control={<Checkbox checked={checked} onChange={(_, v) => setChecked(v)} />} label={`${m.display_name} me ha leído su huella y coincide`} />
              {!checked && <Alert severity="info">Si apruebas sin comprobarla, confías en que el servidor te haya dado la clave correcta. La persona la encuentra en «Claves y recuperación».</Alert>}
            </>
          )}
          {others.length > 0 && <Alert severity="warning">Tú no tienes la clave de {names(others)}: deberá aprobarla otra persona.</Alert>}
        </>
      )}
    </FormDialog>
  );
}

function KeyChanged({ name }: { name: string }) {
  return <Alert severity="error" icon={<GppBadRounded />}>La clave pública de {name} no es la que comprobaste. Puede ser un ataque contra el servidor. No le des acceso hasta hablar con esa persona y con quien administra Zek.</Alert>;
}

export function FingerprintDialog({ member: m, onClose }: { member: Member; onClose: () => void }) {
  const me = useUser();
  const print = useFingerprint(m);
  const trust = useTrust(m).data;
  const [error, setError] = useState<string>();
  const self = m.user_id === me.id;
  const mark = async (verified: boolean) => {
    try {
      await pinPeople([asSigner(m)], verified);
      notify(verified ? 'Huella comprobada.' : 'Marcada como no comprobada.');
      onClose();
    } catch (e) {
      setError(messageOf(e));
    }
  };
  return (
    <Dialog open onClose={onClose} aria-labelledby="print-title">
      <DialogTitle id="print-title">{self ? 'Tu huella' : `Huella de ${m.display_name}`}</DialogTitle>
      <DialogContent>
        <Stack sx={{ gap: 2 }}>
          {trust === 'changed' && <KeyChanged name={m.username} />}
          {print && <Fingerprint value={print} />}
          <Typography>{self ? 'Léesela a quien quiera comprobar que eres tú.' : 'Pídele que te lea la suya, en persona o por llamada. Si coincide cifra a cifra, nadie se ha puesto en medio.'}</Typography>
          {error && <Alert severity="error">{error}</Alert>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cerrar</Button>
        {!self && (trust === 'seen' || trust === 'new') && <Button variant="contained" onClick={() => void mark(true)}>Coincide</Button>}
        {!self && trust === 'verified' && <Button variant="outlined" onClick={() => void mark(false)}>Retirar comprobación</Button>}
      </DialogActions>
    </Dialog>
  );
}

// -------------------------------------------------------- Permisos y revocación

type Exposed = { env: string; keys: string[] }[];

function ExposedDialog({ exposed, onClose }: { exposed: Exposed; onClose: () => void }) {
  return (
    <Dialog open onClose={onClose} aria-labelledby="exposed-title">
      <DialogTitle id="exposed-title">Secretos que conviene cambiar</DialogTitle>
      <DialogContent><ExposedList groups={exposed} /></DialogContent>
      <DialogActions><Button variant="contained" onClick={onClose}>Entendido</Button></DialogActions>
    </Dialog>
  );
}

/** Vuelve a cifrar los entornos que pierde una persona, todos en este navegador. */
function useRotations(member: Member) {
  const org = useOrgId();
  const project = useProjectContext();
  const members = useMembers(org, project.id).data ?? [];
  return async (lost: Environment[], revokeTokens: boolean): Promise<{ rotations: unknown[]; exposed: Exposed }> => {
    const rotations: unknown[] = [];
    const exposed: Exposed = [];
    for (const e of lost.filter((x) => x.has_key)) {
      const r: Rotated = await prepareRotation(org, project.id, e.id, members, { exclude: member.user_id, revokeTokens });
      rotations.push(r.payload);
      exposed.push({ env: e.name, keys: r.exposed });
    }
    return { rotations, exposed };
  };
}

function RotationNotice({ lost, name, tokens, onTokens }: { lost: Environment[]; name: string; tokens: boolean; onTokens: (v: boolean) => void }) {
  const other = lost.filter((e) => !e.has_key);
  return (
    <>
      <Typography>Se generará una clave nueva para {names(lost)} y se volverán a cifrar sus secretos para el resto del equipo. Todo ocurre en este navegador.</Typography>
      <Alert severity="warning">Los Service Tokens que creó {name} dejarán de funcionar. Los demás siguen valiendo.</Alert>
      <FormControlLabel control={<Checkbox checked={tokens} onChange={(_, v) => onTokens(v)} />} label="Revocar también los demás Service Tokens, por si los copió" />
      {other.length > 0 && <Alert severity="warning">No tienes la clave de {names(other)}: perderá el acceso igualmente, pero otra persona tendrá que rotarla.</Alert>}
    </>
  );
}

export function AccessDialog({ member: m, role, onClose }: { member: Member; role: ProjectRole; onClose: () => void }) {
  const org = useOrgId();
  const project = useProjectContext();
  const refresh = useRefreshProject(org, project.id);
  const rotate = useRotations(m);
  const [access, setAccess] = useState<Access>({ role, grants: m.env_access.length || m.role !== 'admin' ? m.env_access : m.keys.map((id) => ({ environment_id: id, can_write: true })) });
  const [exposed, setExposed] = useState<Exposed>();
  const [tokens, setTokens] = useState(false);
  const lost = access.role === 'admin' ? [] : project.environments.filter((e) => m.keys.includes(e.id) && !access.grants.some((g) => g.environment_id === e.id));

  const submit = async () => {
    try {
      const { rotations, exposed: keys } = await rotate(lost, tokens);
      await api('PATCH', `/orgs/${org}/projects/${project.id}/members/${m.user_id}`, { role: access.role, env_access: grantsOf(access), rotations });
      notify(`Permisos de ${m.display_name} actualizados.`);
      if (keys.some((g) => g.keys.length)) setExposed(keys);
      else onClose();
    } finally {
      await refresh();
    }
  };
  if (exposed) return <ExposedDialog exposed={exposed} onClose={onClose} />;
  return (
    <FormDialog title={`Permisos de ${m.display_name}`} submit={lost.length ? 'Guardar y rotar claves' : 'Guardar permisos'} danger={lost.length > 0} onClose={onClose} onSubmit={submit}>
      <AccessEditor envs={project.environments} value={access} onChange={setAccess} />
      {lost.length > 0 && <RotationNotice lost={lost} name={m.display_name} tokens={tokens} onTokens={setTokens} />}
    </FormDialog>
  );
}

export function RevokeDialog({ member: m, onClose }: { member: Member; onClose: () => void }) {
  const org = useOrgId();
  const project = useProjectContext();
  const refresh = useRefreshProject(org, project.id);
  const rotate = useRotations(m);
  const [list, setList] = useState(true);
  const [exposed, setExposed] = useState<Exposed>();
  const [tokens, setTokens] = useState(false);
  const lost = project.environments.filter((e) => m.keys.includes(e.id));

  const submit = async () => {
    try {
      const { rotations, exposed: keys } = await rotate(lost, tokens);
      await api('POST', `/orgs/${org}/projects/${project.id}/members/${m.user_id}/revoke`, { rotations });
      notify(`${m.display_name} ya no tiene acceso.`);
      if (list && lost.length) setExposed(keys);
      else onClose();
    } finally {
      await refresh();
    }
  };
  if (exposed) return <ExposedDialog exposed={exposed} onClose={onClose} />;
  return (
    <FormDialog title={`¿Revocar a ${m.display_name}?`} submit={lost.length ? 'Revocar y rotar claves' : 'Revocar acceso'} danger onClose={onClose} onSubmit={submit}>
      {lost.length > 0 ? (
        <>
          <RotationNotice lost={lost} name={m.display_name} tokens={tokens} onTokens={setTokens} />
          <FormControlLabel control={<Checkbox checked={list} onChange={(_, v) => setList(v)} />} label="Darme la lista de secretos expuestos que debo cambiar en proveedores externos" />
        </>
      ) : (
        <Typography>Todavía no tenía ninguna clave, así que no hace falta rotar nada.</Typography>
      )}
    </FormDialog>
  );
}

// ----------------------------------------------------- Alta desde el equipo

export function AddMemberDialog({ people, onClose }: { people: OrgMember[]; onClose: () => void }) {
  const org = useOrgId();
  const project = useProjectContext();
  const refresh = useRefreshProject(org, project.id);
  const [person, setPerson] = useState<OrgMember | null>(null);
  const [access, setAccess] = useState<Access>({ role: 'developer', grants: [] });
  const submit = async () => {
    if (!person) return;
    await api('POST', `/orgs/${org}/projects/${project.id}/members`, { user_id: person.user_id, role: access.role, env_access: grantsOf(access) });
    await refresh();
    onClose();
    notify(`${person.display_name} se ha unido. Falta aprobar su clave.`);
  };
  return (
    <FormDialog title="Añadir a alguien del equipo" submit="Añadir al proyecto" disabled={!person} onClose={onClose} onSubmit={submit}>
      <Autocomplete
        options={people} value={person} onChange={(_, p) => setPerson(p)} getOptionLabel={(p) => `${p.display_name} (${p.username})`} getOptionKey={(p) => p.user_id} isOptionEqualToValue={(a, b) => a.user_id === b.user_id}
        renderInput={(p) => <TextField {...p} label="Persona" autoFocus />}
      />
      <AccessEditor envs={project.environments} value={access} onChange={setAccess} />
    </FormDialog>
  );
}

export const usePeopleOutside = (members: Member[], enabled: boolean): OrgMember[] => {
  const all = useOrgMembers(useOrgId(), enabled).data ?? [];
  return all.filter((p) => !members.some((m) => m.user_id === p.user_id));
};
