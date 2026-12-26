import { TextField } from '@mui/material';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useNavigate } from 'react-router';
import { api } from '../../api/client';
import { FormDialog } from '../../shared/ui/dialogs';
import { useUi } from '../../stores/ui';

/** Solo para quien administra el servidor. */
export function CreateOrgDialog({ onClose }: { onClose: () => void }) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const setOrg = useUi((s) => s.setOrg);
  const [name, setName] = useState('');
  const submit = async () => {
    const { id } = await api<{ id: string }>('POST', '/orgs', { name: name.trim() });
    await client.invalidateQueries({ queryKey: ['me'] });
    setOrg(id);
    onClose();
    await navigate('/projects');
  };
  return (
    <FormDialog title="Nueva organización" submit="Crear organización" disabled={!name.trim()} onClose={onClose} onSubmit={submit}>
      <TextField label="Nombre de la organización" required autoFocus fullWidth value={name} onChange={(e) => setName(e.target.value)} helperText="Sus proyectos, personas y claves quedan separados de los de las demás." slotProps={{ htmlInput: { maxLength: 128 } }} />
    </FormDialog>
  );
}
