import AddRounded from '@mui/icons-material/AddRounded';
import AutorenewRounded from '@mui/icons-material/AutorenewRounded';
import CompareArrowsRounded from '@mui/icons-material/CompareArrowsRounded';
import ContentCopyRounded from '@mui/icons-material/ContentCopyRounded';
import DeleteRounded from '@mui/icons-material/DeleteRounded';
import EditRounded from '@mui/icons-material/EditRounded';
import HourglassTopRounded from '@mui/icons-material/HourglassTopRounded';
import LayersRounded from '@mui/icons-material/LayersRounded';
import { Box, Button, FormControlLabel, Stack, Switch, Typography } from '@mui/material';
import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { Link, useNavigate } from 'react-router';
import { api, messageOf } from '../../api/client';
import { useOrgId, useRefreshProject } from '../../api/hooks';
import type { Environment } from '../../api/types';
import { plural } from '../../shared/lib/format';
import { ActionsMenu } from '../../shared/ui/ActionsMenu';
import { PageHeader, StateView, Tag } from '../../shared/ui/basics';
import { envIcon } from '../../shared/ui/env';
import { notify } from '../../stores/ui';
import { useProjectContext } from '../projects/ProjectLayout';
import { ApprovalDialog, CloneDialog, DeleteEnvironmentDialog, EnvironmentDialog, RotateDialog, UnprotectDialog } from './EnvironmentDialogs';

type Dialog = { kind: 'create' } | { kind: 'edit' | 'unprotect' | 'approval' | 'delete' | 'clone' | 'rotate'; env: Environment } | null;

export default function EnvironmentsPage() {
  const project = useProjectContext();
  const navigate = useNavigate();
  const org = useOrgId();
  const refresh = useRefreshProject(org, project.id);
  const [dialog, setDialog] = useState<Dialog>(null);
  const close = () => setDialog(null);
  const admin = project.role === 'admin';
  const protect = useMutation({
    mutationFn: (e: Environment) => api('PATCH', `/orgs/${org}/projects/${project.id}/environments/${e.id}`, { name: e.name, slug: e.slug, protected: true, require_approval: e.require_approval, confirm: '' }),
    onSuccess: async (_, e) => {
      await refresh();
      notify(`${e.name} pedirá confirmación antes de cada cambio.`);
    },
    onError: (e) => notify(messageOf(e), 'error'),
  });
  const create = admin && project.is_member && <Button variant="contained" startIcon={<AddRounded />} onClick={() => setDialog({ kind: 'create' })}>Nuevo entorno</Button>;

  return (
    <>
      <PageHeader title="Entornos" description="Cada entorno tiene su propia clave: acceder a uno no permite leer los demás." actions={project.environments.length > 0 && create} />
      {project.environments.length === 0 && (
        <StateView icon={LayersRounded} title={admin ? 'Crea el primer entorno' : 'Aún no tienes entornos asignados'} action={create}>
          {admin ? 'Por ejemplo, Development para trabajar y Production para tus usuarios.' : 'Pide acceso a un administrador del proyecto.'}
        </StateView>
      )}
      <Stack component="ul" sx={{ listStyle: 'none', p: 0, m: 0, gap: '2px' }}>
        {project.environments.map((e) => {
          const Icon = envIcon(e.slug);
          const manage = admin && e.has_key;
          return (
            <Box
              component="li" key={e.id}
              sx={{
                display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 2, p: 2, pl: 2.5, bgcolor: 'var(--md-sys-color-surface-container-low)', borderRadius: 'var(--md-sys-shape-corner-extra-small)',
                '&:first-of-type': { borderTopLeftRadius: 16, borderTopRightRadius: 16 }, '&:last-of-type': { borderBottomLeftRadius: 16, borderBottomRightRadius: 16 },
              }}
            >
              <Icon />
              <Box sx={{ flex: '1 1 220px', minWidth: 0 }}>
                <Stack direction="row" sx={{ gap: 1, alignItems: 'center', flexWrap: 'wrap' }}>
                  <Typography variant="subtitle1" component="h2">{e.name}</Typography>
                  {e.rotation_required && <Tag icon={AutorenewRounded} tone="warning">Rotación recomendada</Tag>}
                  {!e.has_key && <Tag icon={HourglassTopRounded} tone="warning">Clave pendiente</Tag>}
                </Stack>
                <Typography variant="body2" color="textSecondary"><Typography component="span" variant="mono">{e.slug}</Typography>, {plural(e.secrets, 'secreto')}, clave v{e.key_version}</Typography>
              </Box>
              <Stack sx={{ flex: '0 1 300px', gap: 1 }}>
                <FormControlLabel
                  label="Requerir confirmación extra para editar o borrar" sx={{ m: 0, gap: 1 }}
                  control={<Switch checked={e.protected} disabled={!admin || protect.isPending} onChange={() => (e.protected ? setDialog({ kind: 'unprotect', env: e }) : protect.mutate(e))} />}
                />
                <FormControlLabel
                  label="Otra persona debe aprobar los cambios" sx={{ m: 0, gap: 1 }}
                  control={<Switch checked={e.require_approval} disabled={!admin} onChange={() => setDialog({ kind: 'approval', env: e })} />}
                />
              </Stack>
              <Stack direction="row" sx={{ alignItems: 'center', gap: 0.5 }}>
                {e.changes > 0 && <Button component={Link} to={`/projects/${project.id}/changes`}>Ver {plural(e.changes, 'propuesta')}</Button>}
                <Button component={Link} to={`/projects/${project.id}/secrets?env=${e.slug}`} variant="contained" color="secondary">Ir a secretos</Button>
                {admin && (
                  <ActionsMenu
                    label={`Acciones de ${e.name}`}
                    actions={[
                      { label: 'Renombrar', icon: EditRounded, onClick: () => setDialog({ kind: 'edit', env: e }) },
                      manage && project.environments.length > 1 && { label: 'Clonar secretos desde otro entorno', icon: ContentCopyRounded, onClick: () => setDialog({ kind: 'clone', env: e }) },
                      e.has_key && project.environments.length > 1 && { label: 'Comparar con otro entorno', icon: CompareArrowsRounded, onClick: () => void navigate(`/projects/${project.id}/compare?a=${e.slug}`) },
                      manage && { label: 'Rotar clave', icon: AutorenewRounded, onClick: () => setDialog({ kind: 'rotate', env: e }) },
                      { label: 'Eliminar entorno', icon: DeleteRounded, danger: true, onClick: () => setDialog({ kind: 'delete', env: e }) },
                    ]}
                  />
                )}
              </Stack>
            </Box>
          );
        })}
      </Stack>
      {dialog?.kind === 'create' && <EnvironmentDialog onClose={close} />}
      {dialog?.kind === 'edit' && <EnvironmentDialog env={dialog.env} onClose={close} />}
      {dialog?.kind === 'unprotect' && <UnprotectDialog env={dialog.env} onClose={close} />}
      {dialog?.kind === 'approval' && <ApprovalDialog env={dialog.env} onClose={close} />}
      {dialog?.kind === 'delete' && <DeleteEnvironmentDialog env={dialog.env} onClose={close} />}
      {dialog?.kind === 'clone' && <CloneDialog env={dialog.env} onClose={close} />}
      {dialog?.kind === 'rotate' && <RotateDialog env={dialog.env} onClose={close} />}
    </>
  );
}
