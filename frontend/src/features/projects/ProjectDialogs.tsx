import { Alert, TextField, Typography } from '@mui/material';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate, useParams } from 'react-router';
import { api } from '../../api/client';
import { useOrgId, useRefreshProject } from '../../api/hooks';
import { VAULT } from '../../api/query';
import { FormDialog, TypeToConfirm } from '../../shared/ui/dialogs';
import { notify } from '../../stores/ui';

interface Target {
  id: string;
  name: string;
  description: string;
}

export function ProjectSettingsDialog({ project, onClose }: { project: Target; onClose: () => void }) {
  const org = useOrgId();
  const refresh = useRefreshProject(org, project.id);
  const [name, setName] = useState(project.name);
  const [description, setDescription] = useState(project.description);
  const submit = async () => {
    await api('PATCH', `/orgs/${org}/projects/${project.id}`, { name: name.trim(), description: description.trim() });
    await refresh();
    onClose();
    notify('Proyecto actualizado.');
  };
  return (
    <FormDialog title="Configuración del proyecto" submit="Guardar" onClose={onClose} onSubmit={submit} disabled={!name.trim()}>
      <TextField label="Nombre del proyecto" required autoFocus fullWidth value={name} onChange={(e) => setName(e.target.value)} slotProps={{ htmlInput: { maxLength: 128 } }} />
      <TextField label="Descripción (opcional)" multiline minRows={2} fullWidth value={description} onChange={(e) => setDescription(e.target.value)} helperText="No se cifra: no escribas secretos aquí." slotProps={{ htmlInput: { maxLength: 1024 } }} />
    </FormDialog>
  );
}

export function DeleteProjectDialog({ project, onClose }: { project: Target; onClose: () => void }) {
  const org = useOrgId();
  const client = useQueryClient();
  const navigate = useNavigate();
  const { projectId } = useParams();
  const [typed, setTyped] = useState('');
  const submit = async () => {
    await api('POST', `/orgs/${org}/projects/${project.id}/delete`, { confirm: typed });
    if (projectId === project.id) await navigate('/projects');
    client.removeQueries({ queryKey: [VAULT, 'env', org, project.id] });
    client.removeQueries({ queryKey: ['project', org, project.id] });
    await client.invalidateQueries({ queryKey: ['projects', org] });
    onClose();
    notify('Proyecto eliminado.');
  };
  return (
    <FormDialog title={`¿Eliminar ${project.name}?`} submit="Eliminar proyecto" danger onClose={onClose} onSubmit={submit} disabled={typed !== project.name}>
      <Alert severity="error">No se puede deshacer. Se borran sus entornos, secretos, historial, claves y Service Tokens para todo el equipo.</Alert>
      <Typography>Las aplicaciones que usen sus Service Tokens dejarán de recibir secretos de inmediato.</Typography>
      <TypeToConfirm what="el nombre" expected={project.name} value={typed} onChange={setTyped} />
    </FormDialog>
  );
}
