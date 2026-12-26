import AddRounded from '@mui/icons-material/AddRounded';
import CreateNewFolderRounded from '@mui/icons-material/CreateNewFolderRounded';
import DeleteRounded from '@mui/icons-material/DeleteRounded';
import GroupRounded from '@mui/icons-material/GroupRounded';
import KeyRounded from '@mui/icons-material/KeyRounded';
import LayersRounded from '@mui/icons-material/LayersRounded';
import SearchOffRounded from '@mui/icons-material/SearchOffRounded';
import SettingsRounded from '@mui/icons-material/SettingsRounded';
import WarningAmberRounded from '@mui/icons-material/WarningAmberRounded';
import type { SvgIconComponent } from '@mui/icons-material';
import { Box, Button, Card, Link, MenuItem, Stack, TextField, Typography } from '@mui/material';
import { useState } from 'react';
import { Link as RouterLink, useNavigate } from 'react-router';
import { useOrgId, useProjects } from '../../api/hooks';
import type { ProjectSummary } from '../../api/types';
import { plural } from '../../shared/lib/format';
import { ActionsMenu } from '../../shared/ui/ActionsMenu';
import { Loaded, PageHeader, StateView, Tag, When } from '../../shared/ui/basics';
import { matches, SearchField } from '../../shared/ui/SearchField';
import { CreateProjectDialog } from './CreateProjectDialog';
import { DeleteProjectDialog, ProjectSettingsDialog } from './ProjectDialogs';

type Order = 'recent' | 'name';

export default function ProjectsPage() {
  const query = useProjects(useOrgId());
  const [search, setSearch] = useState('');
  const [order, setOrder] = useState<Order>('recent');
  const [dialog, setDialog] = useState<{ kind: 'create' } | { kind: 'settings' | 'delete'; project: ProjectSummary } | null>(null);
  const close = () => setDialog(null);
  const create = <Button variant="contained" startIcon={<AddRounded />} onClick={() => setDialog({ kind: 'create' })}>Nuevo proyecto</Button>;

  return (
    <>
      <PageHeader title="Proyectos" actions={!!query.data?.length && create} />
      <Loaded query={query}>
        {(all) => {
          if (all.length === 0) {
            return <StateView icon={CreateNewFolderRounded} title="Crea tu primer proyecto" action={create}>Un proyecto agrupa los secretos de una aplicación, separados por entornos.</StateView>;
          }
          const list = all
            .filter((p) => matches(search, p.name, p.description))
            .sort((a, b) => (order === 'name' ? a.name.localeCompare(b.name, 'es') : b.updated_at.localeCompare(a.updated_at)));
          return (
            <>
              <Stack direction="row" sx={{ gap: 2, flexWrap: 'wrap', mb: 3 }}>
                <SearchField label="Buscar proyectos" value={search} onChange={setSearch} />
                <TextField select label="Ordenar por" value={order} onChange={(e) => setOrder(e.target.value as Order)} sx={{ minWidth: 180 }}>
                  <MenuItem value="recent">Recientes</MenuItem>
                  <MenuItem value="name">Alfabético</MenuItem>
                </TextField>
              </Stack>
              {list.length === 0 && <StateView icon={SearchOffRounded} title="Ningún proyecto coincide">Prueba con otro nombre.</StateView>}
              <Box component="ul" sx={{ listStyle: 'none', p: 0, m: 0, display: 'grid', gap: 2, gridTemplateColumns: 'repeat(auto-fill, minmax(min(100%, 320px), 1fr))' }}>
                {list.map((p) => (
                  <li key={p.id}><ProjectCard project={p} onSettings={() => setDialog({ kind: 'settings', project: p })} onDelete={() => setDialog({ kind: 'delete', project: p })} /></li>
                ))}
              </Box>
            </>
          );
        }}
      </Loaded>
      {dialog?.kind === 'create' && <CreateProjectDialog onClose={close} />}
      {dialog?.kind === 'settings' && <ProjectSettingsDialog project={dialog.project} onClose={close} />}
      {dialog?.kind === 'delete' && <DeleteProjectDialog project={dialog.project} onClose={close} />}
    </>
  );
}

function ProjectCard({ project: p, onSettings, onDelete }: { project: ProjectSummary; onSettings: () => void; onDelete: () => void }) {
  const navigate = useNavigate();
  const admin = p.role === 'admin';
  const pending = (p.pending_keys ?? 0) + (p.rotations ?? 0);
  return (
    <Card
      sx={{
        position: 'relative', height: '100%', boxSizing: 'border-box', display: 'flex', flexDirection: 'column', gap: 1, p: 2.5,
        bgcolor: 'var(--md-sys-color-surface-container-low)', transition: 'border-radius var(--md-sys-motion-spatial-fast), background-color var(--md-sys-motion-effects-fast)',
        '&:hover': { bgcolor: 'var(--md-sys-color-surface-container)', borderRadius: 'var(--md-sys-shape-corner-extra-large)' },
      }}
    >
      <Stack direction="row" sx={{ alignItems: 'flex-start', gap: 1 }}>
        <Typography variant="h3" component="h2" sx={{ flex: 1, minWidth: 0, overflowWrap: 'anywhere', pt: 1 }}>
          <Link component={RouterLink} to={`/projects/${p.id}/secrets`} color="inherit" underline="none" sx={{ '&::after': { content: '""', position: 'absolute', inset: 0, borderRadius: 'inherit' } }}>{p.name}</Link>
        </Typography>
        <Box sx={{ position: 'relative', zIndex: 1, mr: -1 }}>
          <ActionsMenu
            label={`Acciones de ${p.name}`}
            actions={[
              { label: 'Abrir secretos', icon: KeyRounded, onClick: () => void navigate(`/projects/${p.id}/secrets`) },
              { label: 'Gestionar miembros', icon: GroupRounded, onClick: () => void navigate(`/projects/${p.id}/members`) },
              admin && { label: 'Configuración del proyecto', icon: SettingsRounded, onClick: onSettings },
              admin && { label: 'Eliminar proyecto', icon: DeleteRounded, danger: true, onClick: onDelete },
            ]}
          />
        </Box>
      </Stack>
      {p.description && <Typography className="clamp" variant="body2" color="textSecondary">{p.description}</Typography>}
      <Stack direction="row" sx={{ flexWrap: 'wrap', gap: 2, mt: 'auto', pt: 2 }}>
        <Fact icon={KeyRounded} text={plural(p.secrets, 'secreto')} />
        <Fact icon={LayersRounded} text={plural(p.environments, 'entorno')} />
        <Fact icon={GroupRounded} text={plural(p.members, 'miembro')} />
      </Stack>
      <Stack direction="row" sx={{ alignItems: 'center', gap: 1, minHeight: 28, flexWrap: 'wrap' }}>
        <Typography variant="body2" color="textSecondary" sx={{ flex: 1 }}>Actualizado <When iso={p.updated_at} /></Typography>
        {pending > 0 && <Tag icon={WarningAmberRounded} tone="warning">{plural(pending, 'tarea')}</Tag>}
      </Stack>
    </Card>
  );
}

function Fact({ icon: Icon, text }: { icon: SvgIconComponent; text: string }) {
  return (
    <Typography component="span" variant="body2" sx={{ display: 'inline-flex', alignItems: 'center', gap: 0.75 }}>
      <Icon sx={{ fontSize: 18, color: 'text.secondary' }} /> {text}
    </Typography>
  );
}
