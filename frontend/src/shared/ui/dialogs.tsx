import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, Stack, TextField, Typography, useMediaQuery } from '@mui/material';
import { type ReactNode, type SubmitEvent, useId, useState } from 'react';
import { deriveOwn, type OwnKeys } from '../../features/auth/session';
import { messageOf } from '../../api/client';
import { PasswordField } from './PasswordField';

interface FormDialogProps {
  title: string;
  onClose: () => void;
  /** Si falla, el error se muestra y el diálogo sigue abierto. */
  onSubmit: () => Promise<unknown>;
  submit: string;
  children: ReactNode;
  danger?: boolean;
  disabled?: boolean;
  wide?: boolean;
  cancel?: string;
}

/** Diálogo con formulario: gestiona la espera, el error y el cierre. */
export function FormDialog({ title, onClose, onSubmit, submit, children, danger, disabled, wide, cancel = 'Cancelar' }: FormDialogProps) {
  const id = useId();
  const compact = useMediaQuery('(max-width: 599px)');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  const handle = async (e: SubmitEvent) => {
    e.preventDefault();
    e.stopPropagation();
    setBusy(true);
    setError(undefined);
    try {
      await onSubmit();
    } catch (err) {
      setError(messageOf(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog open onClose={() => !busy && onClose()} aria-labelledby={id} fullScreen={compact && !!wide} maxWidth={wide ? 'md' : 'sm'}>
      <Stack component="form" noValidate autoComplete="off" onSubmit={(e: SubmitEvent) => void handle(e)} sx={{ minHeight: 0, flex: 1 }}>
        <DialogTitle id={id}>{title}</DialogTitle>
        <DialogContent>
          <Stack sx={{ gap: 2.5, pt: 1 }}>
            {children}
            {error && <Alert severity="error">{error}</Alert>}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={onClose} disabled={busy}>{cancel}</Button>
          <Button type="submit" variant="contained" color={danger ? 'error' : 'primary'} loading={busy} loadingPosition="start" disabled={!!disabled}>{submit}</Button>
        </DialogActions>
      </Stack>
    </Dialog>
  );
}

/** Pide la contraseña maestra para una acción sensible y entrega las claves derivadas. */
export function PasswordDialog({ title, children, submit, danger, onClose, onConfirm }: { title: string; children?: ReactNode; submit: string; danger?: boolean; onClose: () => void; onConfirm: (keys: OwnKeys) => Promise<unknown> }) {
  const [password, setPassword] = useState('');
  return (
    <FormDialog title={title} submit={submit} {...(danger && { danger })} disabled={!password} onClose={onClose} onSubmit={async () => onConfirm(await deriveOwn(password))}>
      {children}
      <PasswordField label="Contraseña maestra" autoFocus autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
    </FormDialog>
  );
}

/** Confirmación escribiendo un texto exacto. */
export function TypeToConfirm({ expected, what, note, value, onChange }: { expected: string; what: string; note?: string; value: string; onChange: (v: string) => void }) {
  return (
    <Stack sx={{ gap: 1 }}>
      <Typography variant="body2">
        {note} Escribe {what} <Typography component="strong" variant="mono" sx={{ fontWeight: 600 }}>{expected}</Typography> para confirmar.
      </Typography>
      <TextField fullWidth value={value} onChange={(e) => onChange(e.target.value)} slotProps={{ htmlInput: { 'aria-label': `Escribe ${expected} para confirmar`, spellCheck: false, autoCapitalize: 'off' } }} />
    </Stack>
  );
}
