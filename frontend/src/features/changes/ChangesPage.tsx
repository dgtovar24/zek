import ChatBubbleOutlineRounded from '@mui/icons-material/ChatBubbleOutlineRounded';
import CheckRounded from '@mui/icons-material/CheckRounded';
import RateReviewRounded from '@mui/icons-material/RateReviewRounded';
import VisibilityOffRounded from '@mui/icons-material/VisibilityOffRounded';
import VisibilityRounded from '@mui/icons-material/VisibilityRounded';
import { Alert, Box, Button, Stack, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useEnvironment, useOrgId, useRefreshProject, useUser } from '../../api/hooks';
import { VAULT } from '../../api/query';
import type { Environment } from '../../api/types';
import { approveChange, closeChange, loadChanges, type OpenEnvironment, type Proposal, type ProposedItem } from '../../api/vault';
import { plural } from '../../shared/lib/format';
import { IconAction, Loaded, PageHeader, StateView, Tag, type Tone, When } from '../../shared/ui/basics';
import { FormDialog } from '../../shared/ui/dialogs';
import { type Confirmations, ConfirmProtected, EnvTag, isConfirmed } from '../../shared/ui/env';
import { notify } from '../../stores/ui';
import { useProjectContext } from '../projects/ProjectLayout';
import { SecretValue } from '../secrets/SecretValue';

/** Cambios que esperan a que otra persona los apruebe. */
export default function ChangesPage() {
  const project = useProjectContext();
  const waiting = project.environments.filter((e) => e.changes > 0);
  const readable = waiting.filter((e) => e.has_key);
  const strict = project.environments.some((e) => e.require_approval);
  return (
    <>
      <PageHeader title="Propuestas" description="Cambios que no se aplican hasta que los aprueba una persona distinta de quien los propuso." />
      {waiting.length === 0 && (
        <StateView icon={RateReviewRounded} title="No hay nada que revisar">
          {strict ? 'Cuando alguien proponga un cambio en un entorno que exige aprobación, aparecerá aquí.' : 'Ningún entorno exige aprobación. Se activa en Entornos, con «Otra persona debe aprobar los cambios».'}
        </StateView>
      )}
      <Stack sx={{ gap: 4 }}>
        {readable.map((e) => <EnvChanges key={e.id} env={e} />)}
        {waiting.length > readable.length && <Alert severity="info">Hay propuestas en entornos cuya clave aún no tienes.</Alert>}
      </Stack>
    </>
  );
}

function EnvChanges({ env }: { env: Environment }) {
  const query = useEnvironment(useOrgId(), useProjectContext().id, env.id);
  return (
    <Box component="section" aria-label={`Propuestas de ${env.name}`}>
      <Typography component="h2" sx={{ mb: 1.5 }}><EnvTag env={env} /></Typography>
      <Loaded query={query} rows={2}>{(vault) => <Proposals env={env} vault={vault} />}</Loaded>
    </Box>
  );
}

function Proposals({ env, vault }: { env: Environment; vault: OpenEnvironment }) {
  const { org, project, keyVersion } = vault.ref;
  const query = useQuery({ queryKey: [VAULT, 'changes', org, project, env.id, keyVersion, vault.secrets.map((s) => s.version).join()], queryFn: () => loadChanges(vault), structuralSharing: false });
  return <Loaded query={query} rows={2}>{(list) => <Stack sx={{ gap: 2 }}>{list.map((p) => <Card key={p.id} env={env} vault={vault} proposal={p} />)}</Stack>}</Loaded>;
}

function Card({ env, vault, proposal: p }: { env: Environment; vault: OpenEnvironment; proposal: Proposal }) {
  const mine = p.authorId === useUser().id;
  const [dialog, setDialog] = useState<'approve' | 'close' | null>(null);
  const stale = p.items.some((i) => i.stale);
  return (
    <Stack component="article" aria-label={`Propuesta de ${p.author}`} sx={{ gap: 2, p: 2.5, borderRadius: 'var(--md-sys-shape-corner-large)', bgcolor: 'var(--md-sys-color-surface-container-low)' }}>
      <Typography><strong>{mine ? 'Tú' : p.author}</strong> {mine ? 'propusiste' : 'propone'} {plural(p.items.length, 'cambio')} <When iso={p.createdAt} /></Typography>
      {p.note && <Stack direction="row" sx={{ gap: 1.5, color: 'text.secondary' }}><ChatBubbleOutlineRounded titleAccess="Motivo" fontSize="small" sx={{ mt: 0.25 }} /><Typography sx={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{p.note}</Typography></Stack>}
      <Stack component="ul" sx={{ listStyle: 'none', p: 0, m: 0 }}>{p.items.map((i) => <Item key={i.id} item={i} />)}</Stack>
      {stale && <Alert severity="warning">Algún secreto cambió después de esta propuesta, así que ya no se puede aplicar. {mine ? 'Retírala y vuelve a proponerla' : 'Recházala y pide que la vuelvan a enviar'}.</Alert>}
      <Stack direction="row" sx={{ gap: 1, justifyContent: 'flex-end', alignItems: 'center', flexWrap: 'wrap' }}>
        {mine && <Typography variant="body2" color="textSecondary" sx={{ mr: 'auto' }}>La tiene que aprobar otra persona.</Typography>}
        {(mine || env.can_write) && <Button onClick={() => setDialog('close')}>{mine ? 'Retirar' : 'Rechazar'}</Button>}
        {!mine && env.can_write && <Button variant="contained" startIcon={<CheckRounded />} disabled={stale} onClick={() => setDialog('approve')}>Aprobar y aplicar</Button>}
      </Stack>
      {dialog === 'approve' && <ApproveDialog env={env} vault={vault} proposal={p} onClose={() => setDialog(null)} />}
      {dialog === 'close' && <CloseDialog vault={vault} proposal={p} mine={mine} onClose={() => setDialog(null)} />}
    </Stack>
  );
}

const kinds: Record<ProposedItem['kind'], { text: string; tone: Tone }> = {
  create: { text: 'Se crea', tone: 'success' },
  update: { text: 'Cambia', tone: 'warning' },
  delete: { text: 'A la papelera', tone: 'error' },
  restore: { text: 'Se restaura', tone: 'tertiary' },
};

function Item({ item: { kind, key, before, after } }: { item: ProposedItem }) {
  const [visible, setVisible] = useState(false);
  const parts = before && after ? [
    before.key !== after.key && `pasa a llamarse ${after.key}`,
    before.value !== after.value && 'valor nuevo',
    before.tags.join('\n') !== after.tags.join('\n') && `etiquetas: ${after.tags.join(', ') || 'ninguna'}`,
    before.comment !== after.comment && 'comentario nuevo',
    before.renew_at !== after.renew_at && (after.renew_at ? `renovar antes del ${after.renew_at}` : 'sin fecha de renovación'),
  ].filter(Boolean).join(', ') : '';
  return (
    <Box component="li" sx={{ py: 0.5 }}>
      <Stack direction="row" sx={{ alignItems: 'center', gap: 1.5, minHeight: 48 }}>
        <Box sx={{ flex: 1, minWidth: 0 }}>
          <Stack direction="row" sx={{ gap: 1.5, alignItems: 'center', flexWrap: 'wrap' }}>
            <Tag tone={kinds[kind].tone}>{kinds[kind].text}</Tag>
            <Typography variant="mono" sx={{ fontWeight: 500, overflowWrap: 'anywhere' }}>{key}</Typography>
          </Stack>
          {parts && <Typography variant="body2" color="textSecondary">{parts}</Typography>}
        </Box>
        {(before ?? after) && <IconAction label={`${visible ? 'Ocultar' : 'Ver'} ${key}`} icon={visible ? VisibilityOffRounded : VisibilityRounded} onClick={() => setVisible(!visible)} />}
      </Stack>
      {visible && (
        <Stack component="dl" sx={{ m: 0, mt: 1, mb: 1, gap: 1.5 }}>
          {([['Ahora', before], ['Con el cambio', after]] as const).map(([when, s]) => s && (
            <Box key={when}>
              <Typography component="dt" variant="body2" color="textSecondary">{when}</Typography>
              <Box component="dd" sx={{ m: 0 }}>
                <SecretValue value={s.value} visible />
                {s.comment && <Typography variant="body2" color="textSecondary" sx={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{s.comment}</Typography>}
              </Box>
            </Box>
          ))}
        </Stack>
      )}
    </Box>
  );
}

function ApproveDialog({ env, vault, proposal: p, onClose }: { env: Environment; vault: OpenEnvironment; proposal: Proposal; onClose: () => void }) {
  const refresh = useRefreshProject(vault.ref.org, vault.ref.project);
  const [confirm, setConfirm] = useState<Confirmations>({});
  const submit = async () => {
    try {
      await approveChange(vault.ref, p.id, confirm[env.id] ?? '');
    } finally {
      await refresh();
    }
    onClose();
    notify(`Propuesta de ${p.author} aplicada en ${env.name}.`);
  };
  return (
    <FormDialog title="¿Aprobar y aplicar?" submit="Aprobar y aplicar" disabled={!isConfirmed([env], confirm)} onClose={onClose} onSubmit={submit}>
      <Typography>{plural(p.items.length, 'cambio')} de {p.author} en {env.name}. Los programas lo recibirán la próxima vez que se inicien.</Typography>
      <ConfirmProtected envs={[env]} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}

function CloseDialog({ vault, proposal: p, mine, onClose }: { vault: OpenEnvironment; proposal: Proposal; mine: boolean; onClose: () => void }) {
  const refresh = useRefreshProject(vault.ref.org, vault.ref.project);
  const submit = async () => {
    try {
      await closeChange(vault.ref, p.id);
    } finally {
      await refresh();
    }
    onClose();
    notify(mine ? 'Propuesta retirada.' : `Propuesta de ${p.author} rechazada.`);
  };
  return (
    <FormDialog title={mine ? '¿Retirar tu propuesta?' : `¿Rechazar la propuesta de ${p.author}?`} submit={mine ? 'Retirar' : 'Rechazar'} danger onClose={onClose} onSubmit={submit}>
      <Typography>Se descarta sin cambiar ningún secreto. Queda anotado en la auditoría.</Typography>
    </FormDialog>
  );
}
