import CodeRounded from '@mui/icons-material/CodeRounded';
import LayersRounded from '@mui/icons-material/LayersRounded';
import LockRounded from '@mui/icons-material/LockRounded';
import RocketLaunchRounded from '@mui/icons-material/RocketLaunchRounded';
import ScienceRounded from '@mui/icons-material/ScienceRounded';
import type { SvgIconComponent } from '@mui/icons-material';
import { Alert, Stack, TextField } from '@mui/material';
import type { Environment } from '../../api/types';
import { Tag, type Tone } from './basics';
import { TypeToConfirm } from './dialogs';

export function envIcon(slug: string): SvgIconComponent {
  if (/^(dev|local)/.test(slug)) return CodeRounded;
  if (/^(stag|test|qa|pre)/.test(slug)) return ScienceRounded;
  if (/^(prod|live)/.test(slug)) return RocketLaunchRounded;
  return LayersRounded;
}

export function EnvTag({ env }: { env: Pick<Environment, 'name' | 'slug' | 'protected'> }) {
  const tone: Tone = /^(prod|live)/.test(env.slug) ? 'primary' : /^(stag|test|qa|pre)/.test(env.slug) ? 'tertiary' : 'neutral';
  return (
    <Tag icon={envIcon(env.slug)} tone={tone}>
      {env.name}
      {env.protected && <LockRounded titleAccess="Protegido" sx={{ fontSize: 16 }} />}
    </Tag>
  );
}

export type Confirmations = Record<string, string>;

/** Pide el identificador de cada entorno protegido que se va a modificar. */
export function ConfirmProtected({ envs, value, onChange }: { envs: Environment[]; value: Confirmations; onChange: (v: Confirmations) => void }) {
  const locked = envs.filter((e) => e.protected);
  if (locked.length === 0) return null;
  return (
    <Stack sx={{ gap: 2 }}>
      {locked.map((e) => (
        <TypeToConfirm key={e.id} note={`${e.name} está protegido.`} what="su identificador," expected={e.slug} value={value[e.id] ?? ''} onChange={(v) => onChange({ ...value, [e.id]: v })} />
      ))}
    </Stack>
  );
}

export const isConfirmed = (envs: Environment[], value: Confirmations): boolean => envs.every((e) => !e.protected || value[e.id] === e.slug);

/**
 * Lo que hay que contestar para cambiar secretos en cada entorno. Si exige
 * aprobación no hace falta escribir su nombre: se envía una propuesta.
 */
export function ConfirmChanges({ envs, value, onChange }: { envs: Environment[]; value: Confirmations; onChange: (v: Confirmations) => void }) {
  return (
    <>
      <ConfirmProtected envs={envs.filter((e) => !e.require_approval)} value={value} onChange={onChange} />
      {envs.filter((e) => e.require_approval).map((e) => (
        <Stack key={e.id} sx={{ gap: 2 }}>
          <Alert severity="info">Otra persona tiene que aprobar los cambios en {e.name}: se enviará como propuesta.</Alert>
          <TextField
            label={`Motivo del cambio en ${e.name} (opcional)`} fullWidth value={value[e.id] ?? ''} onChange={(x) => onChange({ ...value, [e.id]: x.target.value })}
            helperText="Lo verá quien la revise. También se cifra." slotProps={{ htmlInput: { maxLength: 500 } }}
          />
        </Stack>
      ))}
    </>
  );
}

export const canChange = (envs: Environment[], value: Confirmations): boolean => isConfirmed(envs.filter((e) => !e.require_approval), value);
