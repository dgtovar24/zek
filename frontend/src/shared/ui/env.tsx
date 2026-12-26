import CodeRounded from '@mui/icons-material/CodeRounded';
import LayersRounded from '@mui/icons-material/LayersRounded';
import LockRounded from '@mui/icons-material/LockRounded';
import RocketLaunchRounded from '@mui/icons-material/RocketLaunchRounded';
import ScienceRounded from '@mui/icons-material/ScienceRounded';
import type { SvgIconComponent } from '@mui/icons-material';
import { Stack } from '@mui/material';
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
