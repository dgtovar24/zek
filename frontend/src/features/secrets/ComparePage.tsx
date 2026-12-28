import CheckCircleRounded from '@mui/icons-material/CheckCircleRounded';
import CompareArrowsRounded from '@mui/icons-material/CompareArrowsRounded';
import ContentCopyRounded from '@mui/icons-material/ContentCopyRounded';
import SwapHorizRounded from '@mui/icons-material/SwapHorizRounded';
import VisibilityOffRounded from '@mui/icons-material/VisibilityOffRounded';
import VisibilityRounded from '@mui/icons-material/VisibilityRounded';
import { Alert, Box, Button, MenuItem, Stack, TextField, Typography } from '@mui/material';
import { useState } from 'react';
import { Link, useSearchParams } from 'react-router';
import { useEnvironment, useOrgId } from '../../api/hooks';
import type { Environment } from '../../api/types';
import type { OpenEnvironment, Secret } from '../../api/vault';
import { plural } from '../../shared/lib/format';
import { IconAction, Loaded, PageHeader, StateView } from '../../shared/ui/basics';
import { useProjectContext } from '../projects/ProjectLayout';
import { CopySecretsDialog } from './BulkDialogs';
import { compare, type Row } from './logic';
import { SecretValue } from './SecretValue';

/** Qué secretos faltan o cambian entre dos entornos. */
export default function ComparePage() {
  const project = useProjectContext();
  const org = useOrgId();
  const [params, setParams] = useSearchParams();
  const envs = project.environments.filter((e) => e.has_key);
  const a = envs.find((e) => e.slug === params.get('a')) ?? envs[0];
  const b = envs.find((e) => e.slug === params.get('b') && e.id !== a?.id) ?? envs.find((e) => e.id !== a?.id);
  const left = useEnvironment(org, project.id, a?.id);
  const right = useEnvironment(org, project.id, b?.id);
  const back = <Button component={Link} to={`/projects/${project.id}/secrets${a ? `?env=${a.slug}` : ''}`}>Volver a los secretos</Button>;

  if (!a || !b) {
    return (
      <>
        <PageHeader title="Comparar entornos" actions={back} />
        <StateView icon={CompareArrowsRounded} title="Hacen falta dos entornos">Solo se pueden comparar los entornos cuya clave tienes.</StateView>
      </>
    );
  }
  const choose = (x: Environment, y: Environment) => setParams({ a: x.slug, b: y.slug }, { replace: true });
  const pick = (label: string, value: Environment, other: Environment, set: (e: Environment) => void) => (
    <TextField select label={label} value={value.id} onChange={(e) => { const next = envs.find((x) => x.id === e.target.value); if (next) set(next); }} sx={{ flex: '1 1 200px', maxWidth: 320 }}>
      {envs.map((e) => <MenuItem key={e.id} value={e.id} disabled={e.id === other.id}>{e.name}</MenuItem>)}
    </TextField>
  );
  return (
    <>
      <PageHeader title="Comparar entornos" description="Se comparan en este navegador, con los valores tal como se guardaron." actions={back} />
      <Stack direction="row" sx={{ gap: 1, alignItems: 'center', flexWrap: 'wrap', mb: 3 }}>
        {pick('Primer entorno', a, b, (e) => choose(e, b))}
        <IconAction label="Intercambiar entornos" icon={SwapHorizRounded} onClick={() => choose(b, a)} />
        {pick('Segundo entorno', b, a, (e) => choose(a, e))}
      </Stack>
      <Loaded query={left} rows={6}>{(x) => <Loaded query={right} rows={6}>{(y) => <Result key={a.id + b.id} a={a} b={b} left={x} right={y} />}</Loaded>}</Loaded>
    </>
  );
}

function Result({ a, b, left, right }: { a: Environment; b: Environment; left: OpenEnvironment; right: OpenEnvironment }) {
  const [copying, setCopying] = useState<{ from: Environment; to: Environment; secrets: Secret[] } | null>(null);
  const d = compare(left.secrets, right.secrets);
  const damaged = left.damaged.length + right.damaged.length;
  const fill = (from: Environment, to: Environment, secrets: Secret[]) => to.can_write && (
    <Button variant="outlined" startIcon={<ContentCopyRounded />} onClick={() => setCopying({ from, to, secrets })}>Copiar a {to.name}</Button>
  );
  return (
    <Stack sx={{ gap: 4 }}>
      {damaged > 0 && <Alert severity="error">{plural(damaged, 'secreto')} no {damaged === 1 ? 'supera' : 'superan'} la comprobación de integridad y no {damaged === 1 ? 'aparece' : 'aparecen'} aquí.</Alert>}
      {d.onlyA.length + d.onlyB.length + d.changed.length === 0 && (
        <StateView icon={CheckCircleRounded} title="No hay diferencias">{d.same.length ? `Los ${d.same.length} secretos son iguales en ${a.name} y ${b.name}.` : 'Ninguno de los dos tiene secretos.'}</StateView>
      )}
      <Group title={`Faltan en ${b.name}`} rows={d.onlyA} a={a} b={b} action={fill(a, b, d.onlyA.flatMap((r) => r.a ?? []))} />
      <Group title={`Faltan en ${a.name}`} rows={d.onlyB} a={a} b={b} action={fill(b, a, d.onlyB.flatMap((r) => r.b ?? []))} />
      <Group title="Con valores distintos" rows={d.changed} a={a} b={b} />
      <Group title="Iguales" rows={d.same} a={a} b={b} />
      {copying && <CopySecretsDialog env={copying.from} secrets={copying.secrets} to={copying.to.id} onClose={() => setCopying(null)} />}
    </Stack>
  );
}

function Group({ title, rows, a, b, action }: { title: string; rows: Row[]; a: Environment; b: Environment; action?: React.ReactNode }) {
  if (rows.length === 0) return null;
  return (
    <Box component="section" aria-label={title}>
      <Stack direction="row" sx={{ alignItems: 'center', justifyContent: 'space-between', gap: 1, flexWrap: 'wrap', mb: 1.5, minHeight: 48 }}>
        <Typography variant="h3" component="h2">{title} ({rows.length})</Typography>
        {action}
      </Stack>
      <Stack component="ul" sx={{ listStyle: 'none', p: 0, m: 0, gap: '2px' }}>
        {rows.map((r) => <Item key={r.key} row={r} a={a} b={b} />)}
      </Stack>
    </Box>
  );
}

function Item({ row, a, b }: { row: Row; a: Environment; b: Environment }) {
  const [visible, setVisible] = useState(false);
  return (
    <Box
      component="li"
      sx={{
        px: 2.5, py: 1, bgcolor: 'var(--md-sys-color-surface-container-low)', borderRadius: 'var(--md-sys-shape-corner-extra-small)',
        '&:first-of-type': { borderTopLeftRadius: 16, borderTopRightRadius: 16 }, '&:last-of-type': { borderBottomLeftRadius: 16, borderBottomRightRadius: 16 },
      }}
    >
      <Stack direction="row" sx={{ alignItems: 'center', gap: 1 }}>
        <Typography variant="mono" sx={{ flex: 1, minWidth: 0, overflowWrap: 'anywhere', fontWeight: 500 }}>{row.key}</Typography>
        <IconAction label={`${visible ? 'Ocultar' : 'Ver'} ${row.key}`} icon={visible ? VisibilityOffRounded : VisibilityRounded} onClick={() => setVisible(!visible)} />
      </Stack>
      {visible && (
        <Stack component="dl" sx={{ m: 0, mb: 1.5, gap: 1.5 }}>
          {([[a, row.a], [b, row.b]] as const).map(([env, s]) => s && (
            <Box key={env.id}>
              <Typography component="dt" variant="body2" color="textSecondary">{env.name}</Typography>
              <Box component="dd" sx={{ m: 0 }}><SecretValue value={s.value} visible /></Box>
            </Box>
          ))}
        </Stack>
      )}
    </Box>
  );
}
