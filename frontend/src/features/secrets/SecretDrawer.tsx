import CloseRounded from '@mui/icons-material/CloseRounded';
import ContentCopyRounded from '@mui/icons-material/ContentCopyRounded';
import DeleteRounded from '@mui/icons-material/DeleteRounded';
import EditRounded from '@mui/icons-material/EditRounded';
import PersonRounded from '@mui/icons-material/PersonRounded';
import SettingsBackupRestoreRounded from '@mui/icons-material/SettingsBackupRestoreRounded';
import VisibilityOffRounded from '@mui/icons-material/VisibilityOffRounded';
import VisibilityRounded from '@mui/icons-material/VisibilityRounded';
import { Alert, Box, Button, Drawer, Stack, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { type ReactNode, useState } from 'react';
import { messageOf } from '../../api/client';
import { VAULT } from '../../api/query';
import type { Environment } from '../../api/types';
import { loadVersions, type OpenEnvironment, type Secret, type SecretVersion } from '../../api/vault';
import { useCopySecret } from '../../shared/hooks/useClipboard';
import { day } from '../../shared/lib/format';
import type { Resolve } from '../../shared/lib/refs';
import { CodeBlock, IconAction, Loaded, Tag, When } from '../../shared/ui/basics';
import { FormDialog } from '../../shared/ui/dialogs';
import { canChange, type Confirmations, ConfirmChanges } from '../../shared/ui/env';
import { run } from '../tokens/snippets';
import { edit } from './logic';
import { PersonalValueDialog, RemovePersonalDialog } from './PersonalDialogs';
import { RenewTag } from './RenewTag';
import { SecretValue } from './SecretValue';
import { announce, useWriter } from './useWriter';

interface Props {
  env: Environment;
  vault: OpenEnvironment;
  secret: Secret;
  resolve: Resolve;
  /** Valor propio de quien mira, si lo tiene. */
  personal: string | undefined;
  onEdit: () => void;
  onClose: () => void;
}

/** Hoja lateral con el detalle y el historial de un secreto. */
export function SecretDrawer({ env, vault, secret, resolve, personal, onEdit, onClose }: Props) {
  const copy = useCopySecret();
  const [visible, setVisible] = useState(false);
  const [restoring, setRestoring] = useState<SecretVersion | null>(null);
  const [own, setOwn] = useState<'edit' | 'remove' | null>(null);
  const result = resolved(resolve, secret);
  const versions = useQuery({ queryKey: [VAULT, 'versions', secret.id, secret.version, vault.ref.keyVersion], queryFn: () => loadVersions(vault, secret.id) });

  return (
    <Drawer
      anchor="right" open onClose={onClose} aria-labelledby="secret-title"
      slotProps={{ paper: { sx: { width: 'min(100vw, 440px)', borderRadius: { sm: 'var(--md-sys-shape-corner-extra-large) 0 0 var(--md-sys-shape-corner-extra-large)' } } } }}
    >
      <Stack direction="row" sx={{ alignItems: 'flex-start', gap: 1, p: 2, pl: 3, pb: 0 }}>
        <Typography id="secret-title" variant="h3" component="h2" sx={{ flex: 1, pt: 1, minWidth: 0, overflowWrap: 'anywhere', fontFamily: 'var(--md-ref-typeface-mono)' }}>{secret.key}</Typography>
        {env.can_write && <IconAction label="Editar" icon={EditRounded} onClick={onEdit} />}
        <IconAction label="Cerrar" icon={CloseRounded} autoFocus onClick={onClose} />
      </Stack>
      <Stack sx={{ gap: 3, p: 3, pt: 2, overflowY: 'auto' }}>
        <Block title="Valor actual">
          <Row
            actions={
              <>
                <IconAction label={visible ? 'Ocultar valor' : 'Ver valor'} icon={visible ? VisibilityOffRounded : VisibilityRounded} onClick={() => setVisible(!visible)} />
                <IconAction label="Copiar valor" icon={ContentCopyRounded} onClick={() => void copy(secret.value, secret.key)} />
              </>
            }
          >
            <SecretValue value={secret.value} visible={visible} />
          </Row>
        </Block>
        {result && (
          <Block title="Resultado, con sus referencias">
            {result.error ? <Alert severity="warning">{result.error}</Alert> : (
              <Row actions={<IconAction label="Copiar resultado" icon={ContentCopyRounded} onClick={() => void copy(result.value, secret.key)} />}><SecretValue value={result.value} visible={visible} /></Row>
            )}
          </Block>
        )}
        <Block title="Tu valor personal">
          {personal === undefined ? (
            <Stack sx={{ alignItems: 'flex-start', gap: 0.5 }}>
              <Typography color="textSecondary">Usas el del equipo. Puedes poner otro que solo veas y uses tú.</Typography>
              <Button startIcon={<PersonRounded />} onClick={() => setOwn('edit')} sx={{ ml: -1 }}>Poner un valor mío</Button>
            </Stack>
          ) : (
            <Row
              actions={
                <>
                  <IconAction label="Editar tu valor" icon={EditRounded} onClick={() => setOwn('edit')} />
                  <IconAction label="Quitar tu valor" icon={DeleteRounded} onClick={() => setOwn('remove')} />
                </>
              }
            >
              <SecretValue value={personal} visible={visible} />
            </Row>
          )}
        </Block>
        {secret.renew_at && (
          <Block title="Renovar antes del">
            <Stack direction="row" sx={{ gap: 1, alignItems: 'center', flexWrap: 'wrap' }}><Typography>{day(`${secret.renew_at}T12:00`)}</Typography><RenewTag date={secret.renew_at} /></Stack>
          </Block>
        )}
        {secret.tags.length > 0 && <Stack direction="row" sx={{ gap: 1, flexWrap: 'wrap' }}>{secret.tags.map((t) => <Tag key={t}>{t}</Tag>)}</Stack>}
        <Block title="Comentario">
          <Typography color={secret.comment ? 'textPrimary' : 'textSecondary'} sx={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{secret.comment || 'Sin comentario.'}</Typography>
        </Block>
        <Block title="Historial">
          <Loaded query={versions} rows={2}>
            {(list) => (
              <Stack component="ol" sx={{ listStyle: 'none', p: 0, m: 0, gap: 0.25 }}>
                {list.map((v) => <Version key={v.version} v={v} current={v.version === secret.version} name={secret.key} canRestore={env.can_write} onRestore={() => setRestoring(v)} />)}
              </Stack>
            )}
          </Loaded>
        </Block>
        <Block title="Usarlo en la terminal"><CodeBlock label="Comando" code={run(env.slug, '…')} /></Block>
      </Stack>
      {own === 'edit' && <PersonalValueDialog env={env} name={secret.key} value={personal ?? ''} onClose={() => setOwn(null)} />}
      {own === 'remove' && <RemovePersonalDialog env={env} name={secret.key} onClose={() => setOwn(null)} />}
      {restoring && <RestoreDialog env={env} secret={secret} version={restoring} onClose={() => setRestoring(null)} />}
    </Drawer>
  );
}

/** Lo que recibe el programa, si el valor usa otros secretos. */
function resolved(resolve: Resolve, s: Secret): { value: string; error?: string } | null {
  try {
    const value = resolve(s.key);
    return value === s.value ? null : { value };
  } catch (e) {
    return { value: '', error: messageOf(e) };
  }
}

function Version({ v, current, name, canRestore, onRestore }: { v: SecretVersion; current: boolean; name: string; canRestore: boolean; onRestore: () => void }) {
  const copy = useCopySecret();
  const [visible, setVisible] = useState(false);
  const { data } = v;
  return (
    <Box component="li" sx={{ p: 2, bgcolor: 'var(--md-sys-color-surface-container)', borderRadius: 'var(--md-sys-shape-corner-extra-small)', '&:first-of-type': { borderTopLeftRadius: 16, borderTopRightRadius: 16 }, '&:last-of-type': { borderBottomLeftRadius: 16, borderBottomRightRadius: 16 } }}>
      <Stack direction="row" sx={{ alignItems: 'center', gap: 1 }}>
        <Box sx={{ flex: 1, minWidth: 0 }}>
          <Stack direction="row" sx={{ gap: 1, alignItems: 'center' }}><Typography variant="subtitle2">v{v.version}</Typography>{current && <Tag tone="primary">Actual</Tag>}</Stack>
          <Typography variant="body2" color="textSecondary">{v.author}, <When iso={v.createdAt} /></Typography>
        </Box>
        {data && !current && (
          <>
            <IconAction label={`${visible ? 'Ocultar' : 'Ver'} valor de v${v.version}`} icon={visible ? VisibilityOffRounded : VisibilityRounded} onClick={() => setVisible(!visible)} />
            <IconAction label={`Copiar valor de v${v.version}`} icon={ContentCopyRounded} onClick={() => void copy(data.value, `${name} v${v.version}`)} />
            {canRestore && <IconAction label={`Restaurar v${v.version}`} icon={SettingsBackupRestoreRounded} onClick={onRestore} />}
          </>
        )}
      </Stack>
      {!data && <Typography variant="body2" color="error">No supera la comprobación de integridad.</Typography>}
      {data && visible && <Box sx={{ mt: 1 }}><SecretValue value={data.value} visible />{data.key !== name && <Typography variant="body2" color="textSecondary">Se llamaba {data.key}.</Typography>}</Box>}
    </Box>
  );
}

function RestoreDialog({ env, secret, version, onClose }: { env: Environment; secret: Secret; version: SecretVersion; onClose: () => void }) {
  const { apply } = useWriter();
  const [confirm, setConfirm] = useState<Confirmations>({});
  const submit = async () => {
    const { data } = version;
    if (!data) return;
    // Se restaura el valor, no el nombre (podría pisar otra clave) ni la fecha de renovación.
    const done = await apply([env], (o) => {
      const now = o.secrets.find((s) => s.id === secret.id);
      return now ? edit(now, { ...data, key: now.key, renew_at: now.renew_at }) : {};
    }, confirm);
    onClose();
    announce(done, () => `${secret.key} vuelve al valor de v${version.version}.`);
  };
  return (
    <FormDialog title={`¿Restaurar v${version.version}?`} submit="Restaurar esta versión" disabled={!canChange([env], confirm)} onClose={onClose} onSubmit={submit}>
      <Typography>Se crea la v{secret.version + 1} con el valor de entonces. El valor actual queda en el historial.</Typography>
      <ConfirmChanges envs={[env]} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}

function Block({ title, children }: { title: string; children: ReactNode }) {
  return <Stack component="section" sx={{ gap: 1 }}><Typography variant="subtitle2" component="h3" color="textSecondary">{title}</Typography>{children}</Stack>;
}

function Row({ actions, children }: { actions: ReactNode; children: ReactNode }) {
  return (
    <Stack direction="row" sx={{ alignItems: 'flex-start', gap: 1, p: 1, pl: 2, borderRadius: 'var(--md-sys-shape-corner-large)', bgcolor: 'var(--md-sys-color-surface-container-highest)' }}>
      <Box sx={{ flex: 1, minWidth: 0, py: 1.25 }}>{children}</Box>
      {actions}
    </Stack>
  );
}
