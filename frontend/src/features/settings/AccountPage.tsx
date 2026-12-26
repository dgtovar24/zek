import ComputerRounded from '@mui/icons-material/ComputerRounded';
import TerminalRounded from '@mui/icons-material/TerminalRounded';
import { Button, List, ListItem, ListItemIcon, ListItemText, MenuItem, Stack, TextField, ToggleButton, ToggleButtonGroup, Typography } from '@mui/material';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, messageOf } from '../../api/client';
import { useUser } from '../../api/hooks';
import type { Me, Session } from '../../api/types';
import { device } from '../../shared/lib/format';
import { Loaded, PageHeader, Section, Tag, When } from '../../shared/ui/basics';
import { notify, type ThemeMode, useUi } from '../../stores/ui';
import { PasskeySection, TotpSection } from './MfaSections';

function useSaveMe(text: string) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: (change: Partial<Me>) => api('PATCH', '/me', change),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ['me'] });
      notify(text);
    },
    onError: (e) => notify(messageOf(e), 'error'),
  });
}

export default function AccountPage() {
  return (
    <>
      <PageHeader title="Tu cuenta" />
      <Profile />
      <TotpSection />
      <PasskeySection />
      <Preferences />
      <Sessions />
    </>
  );
}

function Profile() {
  const me = useUser();
  const [name, setName] = useState(me.display_name);
  const save = useSaveMe('Cambios guardados.');
  return (
    <Section title="Perfil">
      <Stack component="form" onSubmit={(e) => { e.preventDefault(); save.mutate({ display_name: name.trim() }); }} sx={{ gap: 2, width: '100%', maxWidth: 480, alignItems: 'flex-start' }}>
        <TextField label="Nombre" fullWidth value={name} onChange={(e) => setName(e.target.value)} slotProps={{ htmlInput: { maxLength: 128, autoComplete: 'name' } }} />
        <TextField label="Usuario" fullWidth value={me.username} disabled helperText="Forma parte de tu identidad criptográfica: no se puede cambiar." />
        <Button type="submit" variant="contained" disabled={!name.trim() || name.trim() === me.display_name} loading={save.isPending} loadingPosition="start">Guardar cambios</Button>
      </Stack>
    </Section>
  );
}

function Preferences() {
  const me = useUser();
  const theme = useUi((s) => s.theme);
  const setTheme = useUi((s) => s.setTheme);
  const [lock, setLock] = useState(me.auto_lock_minutes);
  const [clip, setClip] = useState(me.clipboard_seconds);
  const save = useSaveMe('Preferencias guardadas.');
  return (
    <Section title="Seguridad en este navegador" description="Zek no guarda nada en el navegador: estas preferencias viven en tu cuenta. El tema se elige en cada visita.">
      <Stack component="form" onSubmit={(e) => { e.preventDefault(); save.mutate({ auto_lock_minutes: lock, clipboard_seconds: clip }); }} sx={{ gap: 2, width: '100%', maxWidth: 480, alignItems: 'flex-start' }}>
        <TextField select label="Bloquear la bóveda sin actividad" fullWidth value={lock} onChange={(e) => setLock(Number(e.target.value) as Me['auto_lock_minutes'])}>
          <MenuItem value={5}>A los 5 minutos</MenuItem>
          <MenuItem value={15}>A los 15 minutos</MenuItem>
          <MenuItem value={30}>A los 30 minutos</MenuItem>
          <MenuItem value={60}>Tras 1 hora</MenuItem>
        </TextField>
        <TextField select label="Vaciar el portapapeles" fullWidth value={clip} onChange={(e) => setClip(Number(e.target.value) as Me['clipboard_seconds'])}>
          <MenuItem value={15}>A los 15 segundos</MenuItem>
          <MenuItem value={30}>A los 30 segundos</MenuItem>
          <MenuItem value={60}>A los 60 segundos</MenuItem>
        </TextField>
        <Button type="submit" variant="contained" disabled={lock === me.auto_lock_minutes && clip === me.clipboard_seconds} loading={save.isPending} loadingPosition="start">Guardar preferencias</Button>
      </Stack>
      <Stack sx={{ gap: 1 }}>
        <Typography variant="subtitle2" id="theme-label">Tema</Typography>
        <ToggleButtonGroup exclusive value={theme} onChange={(_, v: ThemeMode | null) => v && setTheme(v)} aria-labelledby="theme-label">
          <ToggleButton value="auto">Automático</ToggleButton>
          <ToggleButton value="light">Claro</ToggleButton>
          <ToggleButton value="dark">Oscuro</ToggleButton>
        </ToggleButtonGroup>
      </Stack>
    </Section>
  );
}

function Sessions() {
  const client = useQueryClient();
  const query = useQuery({ queryKey: ['sessions'], queryFn: () => api<Session[]>('GET', '/me/sessions') });
  const revoke = useMutation({
    mutationFn: (id: string | null) => (id ? api('DELETE', `/me/sessions/${id}`) : api('POST', '/me/sessions/revoke-others')),
    onSuccess: (_, id) => notify(id ? 'Sesión revocada.' : 'Se han cerrado las demás sesiones.'),
    onError: (e) => notify(messageOf(e), 'error'),
    onSettled: () => client.invalidateQueries({ queryKey: ['sessions'] }),
  });
  return (
    <Section title="Sesiones activas" description="Navegadores y terminales con tu sesión abierta. Si no reconoces alguna, ciérrala y cambia la contraseña maestra.">
      <Loaded query={query} rows={2}>
        {(list) => (
          <>
            <List sx={{ width: '100%' }}>
              {list.map((s) => (
                <ListItem key={s.id} disableGutters secondaryAction={s.current ? <Tag tone="success">Esta sesión</Tag> : <Button color="error" disabled={revoke.isPending} onClick={() => revoke.mutate(s.id)}>Revocar</Button>} sx={{ pr: 14 }}>
                  <ListItemIcon>{s.source === 'cli' ? <TerminalRounded /> : <ComputerRounded />}</ListItemIcon>
                  <ListItemText primary={s.source === 'cli' ? 'CLI de Zek' : device(s.user_agent)} secondary={<>{s.ip}, activa <When iso={s.last_seen} /></>} />
                </ListItem>
              ))}
            </List>
            {list.length > 1 && <Button variant="outlined" loading={revoke.isPending} loadingPosition="start" onClick={() => revoke.mutate(null)}>Cerrar sesión en todos los demás dispositivos</Button>}
          </>
        )}
      </Loaded>
    </Section>
  );
}
