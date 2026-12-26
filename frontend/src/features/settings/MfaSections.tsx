import DeleteRounded from '@mui/icons-material/DeleteRounded';
import KeyRounded from '@mui/icons-material/KeyRounded';
import SecurityRounded from '@mui/icons-material/SecurityRounded';
import { Alert, Button, Dialog, DialogActions, DialogContent, DialogTitle, List, ListItem, ListItemIcon, ListItemText, Stack, TextField, Typography } from '@mui/material';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api } from '../../api/client';
import { useUser } from '../../api/hooks';
import type { Passkey } from '../../api/types';
import { saveText } from '../../shared/lib/files';
import { day, plural } from '../../shared/lib/format';
import { passkeysSupported } from '../../shared/lib/webauthn';
import { CodeBlock, IconAction, Loaded, Section, Tag, When } from '../../shared/ui/basics';
import { FormDialog, PasswordDialog } from '../../shared/ui/dialogs';
import { Qr } from '../../shared/ui/Qr';
import { notify } from '../../stores/ui';
import { addPasskey } from '../auth/session';

type TotpStep = { kind: 'ask' | 'disable' } | { kind: 'scan'; secret: string; uri: string } | { kind: 'codes'; codes: string[] } | null;

export function TotpSection() {
  const me = useUser();
  const client = useQueryClient();
  const [step, setStep] = useState<TotpStep>(null);
  const [code, setCode] = useState('');
  const close = () => {
    setStep(null);
    setCode('');
  };
  const refresh = () => client.invalidateQueries({ queryKey: ['me'] });

  return (
    <Section title="App autenticadora" description="Pide un código de seis cifras al iniciar sesión. Protege tu cuenta aunque alguien adivine la contraseña maestra.">
      {me.totp_enabled ? (
        <>
          <Tag icon={SecurityRounded} tone="success">Activada</Tag>
          <Typography>Te quedan {plural(me.backup_codes_left, 'código')} de respaldo.</Typography>
          <Button variant="outlined" color="error" onClick={() => setStep({ kind: 'disable' })}>Desactivar 2FA</Button>
        </>
      ) : (
        <Button variant="contained" color="secondary" startIcon={<SecurityRounded />} onClick={() => setStep({ kind: 'ask' })}>Activar 2FA</Button>
      )}
      {step?.kind === 'ask' && (
        <PasswordDialog title="Activar 2FA" submit="Continuar" onClose={close} onConfirm={async (own) => setStep({ kind: 'scan', ...(await api<{ secret: string; uri: string }>('POST', '/me/totp', { auth_secret: own.authSecret })) })}>
          <Typography>Confirma que eres tú antes de cambiar cómo se protege la cuenta.</Typography>
        </PasswordDialog>
      )}
      {step?.kind === 'scan' && (
        <FormDialog
          title="Escanea el código" submit="Activar" disabled={code.length !== 6} onClose={close}
          onSubmit={async () => {
            const { backup_codes } = await api<{ backup_codes: string[] }>('POST', '/me/totp/enable', { code });
            setStep({ kind: 'codes', codes: backup_codes });
            await refresh();
          }}
        >
          <Stack direction={{ xs: 'column', sm: 'row' }} sx={{ gap: 2, alignItems: 'center' }}>
            <Qr text={step.uri} label="Código QR para la app autenticadora" />
            <Typography component="div">¿No puedes escanearlo? Escribe esta clave en la app:<br /><Typography component="code" variant="mono" data-testid="totp-secret" sx={{ overflowWrap: 'anywhere' }}>{step.secret}</Typography></Typography>
          </Stack>
          <TextField label="Código de seis cifras" autoFocus fullWidth value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, '').slice(0, 6))} slotProps={{ htmlInput: { inputMode: 'numeric', autoComplete: 'one-time-code' } }} />
        </FormDialog>
      )}
      {step?.kind === 'codes' && (
        <Dialog open aria-labelledby="codes-title">
          <DialogTitle id="codes-title">Guarda tus códigos de respaldo</DialogTitle>
          <DialogContent>
            <Stack sx={{ gap: 2 }}>
              <Alert severity="warning">Cada uno sirve una vez si pierdes el teléfono. No volverán a mostrarse.</Alert>
              <CodeBlock label="Códigos de respaldo" code={step.codes.join('\n')} />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => saveText(`${step.codes.join('\n')}\n`, 'zek-codigos-de-respaldo.txt')}>Descargar</Button>
            <Button variant="contained" onClick={close}>Ya los he guardado</Button>
          </DialogActions>
        </Dialog>
      )}
      {step?.kind === 'disable' && (
        <PasswordDialog
          title="¿Desactivar la app autenticadora?" submit="Desactivar 2FA" danger onClose={close}
          onConfirm={async (own) => {
            await api('POST', '/me/totp/disable', { auth_secret: own.authSecret });
            await refresh();
            close();
            notify('App autenticadora desactivada.');
          }}
        >
          <Typography>Bastará con tu contraseña maestra para entrar. También se borran los códigos de respaldo.</Typography>
        </PasswordDialog>
      )}
    </Section>
  );
}

export function PasskeySection() {
  const client = useQueryClient();
  const query = useQuery({ queryKey: ['passkeys'], queryFn: () => api<Passkey[]>('GET', '/me/passkeys') });
  const [adding, setAdding] = useState(false);
  const [name, setName] = useState('');
  const [removing, setRemoving] = useState<Passkey | null>(null);
  const refresh = () => Promise.all([client.invalidateQueries({ queryKey: ['passkeys'] }), client.invalidateQueries({ queryKey: ['me'] })]);

  return (
    <Section title="Passkeys" description="Entra con tu huella, tu cara o una llave de seguridad. Las compatibles también abren la bóveda sin escribir la contraseña.">
      <Loaded query={query} rows={1}>
        {(list) =>
          list.length > 0 && (
            <List sx={{ width: '100%' }}>
              {list.map((p) => (
                <ListItem key={p.id} disableGutters secondaryAction={<IconAction label={`Eliminar ${p.name}`} icon={DeleteRounded} onClick={() => setRemoving(p)} />}>
                  <ListItemIcon><KeyRounded /></ListItemIcon>
                  <ListItemText
                    primary={p.name}
                    secondary={<>{p.prf_keys ? 'Inicia sesión y abre la bóveda' : 'Solo inicia sesión; pide la contraseña para abrir la bóveda'}. Creada el {day(p.created_at)}{p.last_used_at && <>, usada <When iso={p.last_used_at} /></>}.</>}
                  />
                </ListItem>
              ))}
            </List>
          )
        }
      </Loaded>
      {passkeysSupported() ? <Button variant="contained" color="secondary" startIcon={<KeyRounded />} onClick={() => setAdding(true)}>Registrar nueva passkey</Button> : <Typography color="textSecondary">Este navegador no admite passkeys.</Typography>}
      {adding && (
        <PasswordDialog
          title="Registrar passkey" submit="Continuar" onClose={() => setAdding(false)}
          onConfirm={async (own) => {
            const opens = await addPasskey(own, name.trim() || 'Passkey');
            await refresh();
            setAdding(false);
            setName('');
            notify(opens ? 'Passkey registrada. También abre la bóveda.' : 'Passkey registrada. Para abrir la bóveda seguirás usando la contraseña.');
          }}
        >
          <TextField label="Nombre" placeholder="Portátil del trabajo" fullWidth value={name} onChange={(e) => setName(e.target.value)} slotProps={{ htmlInput: { maxLength: 64 } }} />
        </PasswordDialog>
      )}
      {removing && (
        <PasswordDialog
          title={`¿Eliminar ${removing.name}?`} submit="Eliminar passkey" danger onClose={() => setRemoving(null)}
          onConfirm={async (own) => {
            await api('POST', `/me/passkeys/${removing.id}/delete`, { auth_secret: own.authSecret });
            await refresh();
            setRemoving(null);
            notify('Passkey eliminada.');
          }}
        >
          <Typography>Dejará de servir para entrar. Bórrala también en tu dispositivo o gestor de contraseñas.</Typography>
        </PasswordDialog>
      )}
    </Section>
  );
}
