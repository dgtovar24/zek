import AddRounded from '@mui/icons-material/AddRounded';
import DeleteRounded from '@mui/icons-material/DeleteRounded';
import EditRounded from '@mui/icons-material/EditRounded';
import VisibilityOffRounded from '@mui/icons-material/VisibilityOffRounded';
import VisibilityRounded from '@mui/icons-material/VisibilityRounded';
import { Button, Dialog, DialogActions, DialogContent, DialogTitle, InputAdornment, List, ListItem, ListItemText, Stack, TextField, Typography } from '@mui/material';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useOrgId, usePersonal } from '../../api/hooks';
import { VAULT } from '../../api/query';
import type { Environment } from '../../api/types';
import { loadPersonal, savePersonal } from '../../api/vault';
import { envName } from '../../shared/lib/dotenv';
import { IconAction, Loaded } from '../../shared/ui/basics';
import { FormDialog } from '../../shared/ui/dialogs';
import { notify } from '../../stores/ui';
import { useProjectContext } from '../projects/ProjectLayout';
import { toName } from './logic';

/** Cambia los valores personales sobre los últimos guardados, no sobre los de pantalla. */
function useSavePersonal(env: Environment) {
  const org = useOrgId();
  const project = useProjectContext();
  const client = useQueryClient();
  return async (change: (values: Record<string, string>) => Record<string, string>) => {
    const now = await loadPersonal(org, project.id, env.id);
    await savePersonal(org, project.id, env.id, now, change(now.values));
    await client.invalidateQueries({ queryKey: [VAULT, 'personal', org, project.id] });
  };
}

/** Escribe un valor propio. Con name, la clave ya está decidida. */
export function PersonalValueDialog({ env, name, value: initial = '', onClose }: { env: Environment; name?: string; value?: string; onClose: () => void }) {
  const save = useSavePersonal(env);
  const [key, setKey] = useState(name ?? '');
  const [value, setValue] = useState(initial);
  const [visible, setVisible] = useState(!initial);
  const bad = key !== '' && !envName.test(key);
  const submit = async () => {
    await save((v) => ({ ...v, [key]: value }));
    onClose();
    notify(`Tu valor de ${key} en ${env.name} está guardado. Solo lo ves tú.`);
  };
  return (
    <FormDialog title={name ? `Tu valor de ${name}` : 'Nuevo valor personal'} submit="Guardar solo para mí" disabled={!key || bad || !value} onClose={onClose} onSubmit={submit}>
      <Typography>Sustituye al del equipo cuando ejecutas <Typography component="code" variant="mono">zek run</Typography> con tu cuenta. Nadie más puede leerlo.</Typography>
      {!name && (
        <TextField
          label="Clave" required autoFocus fullWidth value={key} onChange={(e) => setKey(toName(e.target.value))} error={bad} helperText={bad ? 'Usa letras, números y guiones bajos, sin empezar por un número.' : 'Puede ser una del equipo o una que solo uses tú.'}
          slotProps={{ htmlInput: { spellCheck: false, autoComplete: 'off', style: { fontFamily: 'var(--md-ref-typeface-mono)' } } }}
        />
      )}
      <TextField
        label="Valor" required multiline minRows={2} maxRows={8} fullWidth autoFocus={!!name} value={value} onChange={(e) => setValue(e.target.value)}
        slotProps={{
          htmlInput: { spellCheck: false, autoComplete: 'off', autoCapitalize: 'off', 'data-1p-ignore': true, 'data-lpignore': 'true', style: { fontFamily: 'var(--md-ref-typeface-mono)', ...(!visible && { WebkitTextSecurity: 'disc' }) } },
          input: { endAdornment: <InputAdornment position="end"><IconAction label={visible ? 'Ocultar valor' : 'Mostrar valor'} icon={visible ? VisibilityOffRounded : VisibilityRounded} edge="end" onClick={() => setVisible(!visible)} /></InputAdornment> },
        }}
      />
    </FormDialog>
  );
}

export function RemovePersonalDialog({ env, name, onClose }: { env: Environment; name: string; onClose: () => void }) {
  const save = useSavePersonal(env);
  const submit = async () => {
    await save((v) => Object.fromEntries(Object.entries(v).filter(([k]) => k !== name)));
    onClose();
    notify(`Has quitado tu valor de ${name}.`);
  };
  return (
    <FormDialog title={`¿Quitar tu valor de ${name}?`} submit="Quitar mi valor" danger onClose={onClose} onSubmit={submit}>
      <Typography>No pasa por la papelera. Desde ahora usarás el valor del equipo, si lo hay.</Typography>
    </FormDialog>
  );
}

/** Todos los valores propios de un entorno, también los que no tiene el equipo. */
export function PersonalDialog({ env, onClose }: { env: Environment; onClose: () => void }) {
  const query = usePersonal(useOrgId(), useProjectContext().id, env.id);
  const [open, setOpen] = useState<{ kind: 'edit' | 'remove'; name?: string } | null>(null);
  const close = () => setOpen(null);
  return (
    <Dialog open onClose={onClose} aria-labelledby="personal-title" maxWidth="sm" fullWidth>
      <DialogTitle id="personal-title">Mis valores en {env.name}</DialogTitle>
      <DialogContent>
        <Stack sx={{ gap: 2 }}>
          <Typography>Son solo tuyos: van cifrados para ti y sustituyen a los del equipo cuando ejecutas <Typography component="code" variant="mono">zek run</Typography> con tu cuenta.</Typography>
          <Loaded query={query} rows={2}>
            {({ values }) => {
              const names = Object.keys(values).sort();
              return (
                <>
                  {names.length === 0 ? <Typography color="textSecondary">Aún no tienes ninguno en este entorno.</Typography> : (
                    <List disablePadding>
                      {names.map((k) => (
                        <ListItem key={k} disableGutters secondaryAction={<><IconAction label={`Editar tu valor de ${k}`} icon={EditRounded} onClick={() => setOpen({ kind: 'edit', name: k })} /><IconAction label={`Quitar tu valor de ${k}`} icon={DeleteRounded} onClick={() => setOpen({ kind: 'remove', name: k })} /></>}>
                          <ListItemText primary={k} slotProps={{ primary: { variant: 'mono', sx: { pr: 9, overflowWrap: 'anywhere' } } }} />
                        </ListItem>
                      ))}
                    </List>
                  )}
                  {open?.kind === 'edit' && <PersonalValueDialog env={env} {...(open.name && { name: open.name, value: values[open.name] ?? '' })} onClose={close} />}
                  {open?.kind === 'remove' && open.name && <RemovePersonalDialog env={env} name={open.name} onClose={close} />}
                </>
              );
            }}
          </Loaded>
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose}>Cerrar</Button>
        <Button variant="contained" startIcon={<AddRounded />} disabled={!query.data} onClick={() => setOpen({ kind: 'edit' })}>Añadir un valor mío</Button>
      </DialogActions>
    </Dialog>
  );
}
