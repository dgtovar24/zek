import { Checkbox, FormControl, FormControlLabel, FormGroup, FormLabel, TextField } from '@mui/material';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { useOrgId } from '../../api/hooks';
import { createProject, type EnvDraft } from '../../api/vault';
import { FormDialog } from '../../shared/ui/dialogs';
import { notify } from '../../stores/ui';

const defaults: EnvDraft[] = [
  { name: 'Development', slug: 'dev', protected: false },
  { name: 'Staging', slug: 'staging', protected: false },
  { name: 'Production', slug: 'prod', protected: true },
];

export function CreateProjectDialog({ onClose }: { onClose: () => void }) {
  const org = useOrgId();
  const navigate = useNavigate();
  const client = useQueryClient();
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [chosen, setChosen] = useState(new Set(defaults.map((d) => d.slug)));

  const toggle = (slug: string) => {
    const next = new Set(chosen);
    if (!next.delete(slug)) next.add(slug);
    setChosen(next);
  };
  const submit = async () => {
    const id = await createProject(org, name.trim(), description.trim(), defaults.filter((d) => chosen.has(d.slug)));
    await client.invalidateQueries({ queryKey: ['projects', org] });
    onClose();
    notify('Proyecto creado y claves generadas.');
    await navigate(`/projects/${id}/${chosen.size ? 'secrets' : 'environments'}`);
  };

  return (
    <FormDialog title="Nuevo proyecto" submit="Crear proyecto" onClose={onClose} onSubmit={submit} disabled={!name.trim()}>
      <TextField label="Nombre del proyecto" required autoFocus fullWidth value={name} onChange={(e) => setName(e.target.value)} slotProps={{ htmlInput: { maxLength: 128 } }} />
      <TextField label="Descripción (opcional)" multiline minRows={2} fullWidth value={description} onChange={(e) => setDescription(e.target.value)} helperText="El nombre y la descripción no se cifran: no escribas secretos aquí." slotProps={{ htmlInput: { maxLength: 1024 } }} />
      <FormControl component="fieldset">
        <FormLabel component="legend">Entornos iniciales</FormLabel>
        <FormGroup>
          {defaults.map((d) => (
            <FormControlLabel key={d.slug} control={<Checkbox checked={chosen.has(d.slug)} onChange={() => toggle(d.slug)} />} label={d.protected ? `${d.name} (protegido: pide confirmación al editar)` : d.name} />
          ))}
        </FormGroup>
      </FormControl>
    </FormDialog>
  );
}
