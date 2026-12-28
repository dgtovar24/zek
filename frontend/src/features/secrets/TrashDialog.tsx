import DeleteForeverRounded from '@mui/icons-material/DeleteForeverRounded';
import RestoreFromTrashRounded from '@mui/icons-material/RestoreFromTrashRounded';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, List, ListItem, ListItemText, Stack, Typography } from '@mui/material';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useRefreshProject } from '../../api/hooks';
import { VAULT } from '../../api/query';
import type { Environment } from '../../api/types';
import { loadTrash, type OpenEnvironment, purgeTrash, type Trashed } from '../../api/vault';
import { ago, day } from '../../shared/lib/format';
import { IconAction, Loaded } from '../../shared/ui/basics';
import { FormDialog } from '../../shared/ui/dialogs';
import { canChange, type Confirmations, ConfirmChanges, ConfirmProtected, isConfirmed } from '../../shared/ui/env';
import { notify } from '../../stores/ui';
import { useProjectContext } from '../projects/ProjectLayout';
import { announce, useWriter } from './useWriter';

/** Secretos borrados en los últimos 30 días. */
export function TrashDialog({ env, vault, onClose }: { env: Environment; vault: OpenEnvironment; onClose: () => void }) {
  const admin = useProjectContext().role === 'admin';
  const { org, project } = vault.ref;
  const [open, setOpen] = useState<{ kind: 'restore' | 'purge'; secret: Trashed } | null>(null);
  const query = useQuery({ queryKey: [VAULT, 'trash', org, project, env.id, vault.ref.keyVersion], queryFn: () => loadTrash(vault), staleTime: 0 });
  const close = () => setOpen(null);
  return (
    <Dialog open onClose={onClose} aria-labelledby="trash-title" maxWidth="sm" fullWidth>
      <DialogTitle id="trash-title">Papelera de {env.name}</DialogTitle>
      <DialogContent>
        <Loaded query={query}>
          {(list) => list.length === 0 ? <Typography color="textSecondary">Está vacía. Lo que elimines se podrá recuperar durante 30 días.</Typography> : (
            <List disablePadding>
              {list.map((s) => (
                <ListItem
                  key={s.id} disableGutters
                  secondaryAction={
                    <>
                      {env.can_write && <IconAction label={`Restaurar ${s.key}`} icon={RestoreFromTrashRounded} onClick={() => setOpen({ kind: 'restore', secret: s })} />}
                      {admin && <IconAction label={`Borrar ${s.key} para siempre`} icon={DeleteForeverRounded} onClick={() => setOpen({ kind: 'purge', secret: s })} />}
                    </>
                  }
                >
                  <ListItemText
                    primary={s.key} secondary={`La eliminó ${s.deletedBy} ${ago(s.deletedAt)}. Desaparece el ${day(s.purgeAt)}.`}
                    slotProps={{ primary: { variant: 'mono', sx: { pr: 9, overflowWrap: 'anywhere' } }, secondary: { sx: { pr: 9 } } }}
                  />
                </ListItem>
              ))}
            </List>
          )}
        </Loaded>
      </DialogContent>
      <DialogActions><Button onClick={onClose}>Cerrar</Button></DialogActions>
      {open?.kind === 'restore' && <RestoreDialog env={env} vault={vault} secret={open.secret} onClose={close} />}
      {open?.kind === 'purge' && <PurgeDialog env={env} vault={vault} secret={open.secret} onClose={close} />}
    </Dialog>
  );
}

interface Props {
  env: Environment;
  vault: OpenEnvironment;
  secret: Trashed;
  onClose: () => void;
}

function RestoreDialog({ env, vault, secret, onClose }: Props) {
  const { apply } = useWriter();
  const [confirm, setConfirm] = useState<Confirmations>({});
  const clash = vault.secrets.some((s) => s.key === secret.key);
  const submit = async () => {
    const done = await apply([env], (o) => (o.secrets.some((s) => s.key === secret.key) ? {} : { restore: [secret.id] }), confirm);
    onClose();
    announce(done, () => `${secret.key} ha vuelto a ${env.name}.`, `Ya hay otra ${secret.key} en ${env.name}.`);
  };
  return (
    <FormDialog title={`¿Restaurar ${secret.key}?`} submit="Restaurar" disabled={clash || !canChange([env], confirm)} onClose={onClose} onSubmit={submit}>
      {clash ? <Alert severity="warning">Ya hay otra {secret.key} en {env.name}. Elimínala o cámbiale el nombre antes de recuperar esta.</Alert> : (
        <Stack sx={{ gap: 2 }}>
          <Typography>Vuelve con el valor que tenía y todo su historial.</Typography>
          <ConfirmChanges envs={[env]} value={confirm} onChange={setConfirm} />
        </Stack>
      )}
    </FormDialog>
  );
}

function PurgeDialog({ env, vault, secret, onClose }: Props) {
  const refresh = useRefreshProject(vault.ref.org, vault.ref.project);
  const [confirm, setConfirm] = useState<Confirmations>({});
  const submit = async () => {
    await purgeTrash(vault.ref, [secret.id], confirm[env.id] ?? '');
    await refresh();
    onClose();
    notify(`${secret.key} se ha borrado para siempre.`);
  };
  return (
    <FormDialog title={`¿Borrar ${secret.key} para siempre?`} submit="Borrar para siempre" danger disabled={!isConfirmed([env], confirm)} onClose={onClose} onSubmit={submit}>
      <Alert severity="error">No se puede deshacer: se borra también su historial. Seguirá en las copias de seguridad del servidor hasta que se renueven.</Alert>
      <ConfirmProtected envs={[env]} value={confirm} onChange={setConfirm} />
    </FormDialog>
  );
}
