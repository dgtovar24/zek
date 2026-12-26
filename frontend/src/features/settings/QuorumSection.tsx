import GroupsRounded from '@mui/icons-material/GroupsRounded';
import { Alert, Autocomplete, Button, List, ListItem, ListItemText, MenuItem, Stack, TextField, Typography } from '@mui/material';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, messageOf } from '../../api/client';
import { useOrgId, useOrgMembers, useQuorum, useUser } from '../../api/hooks';
import type { OrgMember, Quorum } from '../../api/types';
import { approveQuorumRequest } from '../../api/vault';
import { day, plural } from '../../shared/lib/format';
import { Loaded, Section, When } from '../../shared/ui/basics';
import { FormDialog, PasswordDialog } from '../../shared/ui/dialogs';
import { notify } from '../../stores/ui';
import { coverQuorum, finishQuorum, startQuorum } from './quorum';

function useQuorumAction<T>(fn: (v: T) => Promise<string>) {
  const org = useOrgId();
  const client = useQueryClient();
  return useMutation({ mutationFn: fn, onSuccess: (text) => notify(text), onError: (e) => notify(messageOf(e), 'error'), onSettled: () => client.invalidateQueries({ queryKey: ['quorum', org] }) });
}

/** Solicitudes abiertas y copias pendientes: lo que le toca a cada persona. */
export function QuorumDuties({ q }: { q: Quorum }) {
  const org = useOrgId();
  const me = useUser();
  const approve = useQuorumAction(async (r: Quorum['requests'][number]) => {
    await approveQuorumRequest(org, r);
    return `Fragmento entregado a ${r.display_name}.`;
  });
  const cancel = useQuorumAction(async (id: string) => {
    await api('DELETE', `/orgs/${org}/recovery/requests/${id}`);
    return 'Solicitud cancelada.';
  });
  const finish = useQuorumAction(async (id: string) => `Has recuperado ${plural(await finishQuorum(org, me, q, id), 'clave')}. Ya puedes abrir esos entornos.`);
  const cover = useQuorumAction(async () => `${plural(await coverQuorum(org), 'entorno protegido', 'entornos protegidos')} por el quórum.`);

  return (
    <>
      {q.uncovered.length > 0 && (
        <Alert severity="warning" action={<Button color="inherit" loading={cover.isPending} onClick={() => cover.mutate(undefined)}>Proteger ahora</Button>}>
          {plural(q.uncovered.length, 'entorno')} de los que tienes la clave no {q.uncovered.length === 1 ? 'está cubierto' : 'están cubiertos'} por el quórum.
        </Alert>
      )}
      {q.requests.length > 0 && (
        <List sx={{ width: '100%' }}>
          {q.requests.map((r) => {
            const mine = r.user_id === me.id;
            const ready = r.approvals >= q.threshold;
            return (
              <ListItem key={r.id} disableGutters sx={{ flexWrap: 'wrap', gap: 1 }}>
                <ListItemText primary={mine ? 'Tu solicitud de recuperación' : `${r.display_name} pide recuperar el acceso`} secondary={<>«{r.reason}», <When iso={r.created_at} />. {r.approvals} de {q.threshold} fragmentos.</>} sx={{ flex: '1 1 260px' }} />
                {mine && ready && <Button variant="contained" loading={finish.isPending} loadingPosition="start" onClick={() => finish.mutate(r.id)}>Recuperar claves</Button>}
                {q.is_custodian && !r.approved_by_me && <Button variant="contained" loading={approve.isPending} loadingPosition="start" onClick={() => approve.mutate(r)}>Entregar mi fragmento</Button>}
                <Button disabled={cancel.isPending} onClick={() => cancel.mutate(r.id)}>{mine ? 'Cancelar' : 'Rechazar'}</Button>
              </ListItem>
            );
          })}
        </List>
      )}
    </>
  );
}

type Dialog = 'start' | 'stop' | 'request' | null;

export function QuorumSection() {
  const org = useOrgId();
  const query = useQuorum(org);
  const client = useQueryClient();
  const [dialog, setDialog] = useState<Dialog>(null);
  const close = () => setDialog(null);
  return (
    <Section title="Recuperación por quórum" description="Si todas las personas con acceso a un entorno se marchan, varios custodios juntos pueden recuperar su clave. Ninguno puede hacerlo a solas, y el servidor tampoco.">
      <Loaded query={query} rows={1}>
        {(q) =>
          q.enabled ? (
            <>
              <Typography>Hacen falta <strong>{q.threshold} de {q.shares}</strong> custodios. Activada el {day(q.created_at)} por {q.created_by.username}.</Typography>
              <Typography color="textSecondary">Custodios: {q.custodians.map((c) => c.display_name).join(', ')}.</Typography>
              {q.custodians.length < q.shares && (
                <Alert severity={q.custodians.length < q.threshold ? 'error' : 'warning'}>
                  {q.custodians.length < q.threshold ? 'Ya no quedan custodios suficientes: la recuperación es imposible.' : 'Algún custodio dejó la organización, pero conserva su fragmento.'} Desactívala y vuelve a crearla.
                </Alert>
              )}
              <QuorumDuties q={q} />
              <Stack direction="row" sx={{ gap: 1, flexWrap: 'wrap' }}>
                <Button variant="outlined" onClick={() => setDialog('request')}>Solicitar recuperación</Button>
                <Button color="error" onClick={() => setDialog('stop')}>Desactivar</Button>
              </Stack>
            </>
          ) : (
            <Button variant="contained" color="secondary" startIcon={<GroupsRounded />} onClick={() => setDialog('start')}>Activar recuperación</Button>
          )
        }
      </Loaded>
      {dialog === 'start' && <StartDialog onClose={close} />}
      {dialog === 'request' && <RequestDialog onClose={close} />}
      {dialog === 'stop' && (
        <PasswordDialog
          title="¿Desactivar la recuperación?" submit="Desactivar" danger onClose={close}
          onConfirm={async ({ authSecret }) => {
            await api('POST', `/orgs/${org}/recovery/delete`, { auth_secret: authSecret });
            await client.invalidateQueries({ queryKey: ['quorum', org] });
            close();
            notify('Recuperación por quórum desactivada.');
          }}
        >
          <Typography>Se borran los fragmentos y las copias de recuperación. Las claves de tu equipo no cambian.</Typography>
        </PasswordDialog>
      )}
    </Section>
  );
}

function StartDialog({ onClose }: { onClose: () => void }) {
  const org = useOrgId();
  const people = useOrgMembers(org).data ?? [];
  const [chosen, setChosen] = useState<OrgMember[]>([]);
  const [threshold, setThreshold] = useState(2);
  const max = Math.max(2, chosen.length);
  const need = Math.min(threshold, max);
  const submit = async () => {
    const n = await startQuorum(org, chosen, need);
    onClose();
    notify(`Recuperación activada. ${plural(n, 'entorno cubierto', 'entornos cubiertos')}.`);
  };
  return (
    <FormDialog title="Activar la recuperación por quórum" submit="Repartir fragmentos" disabled={chosen.length < 2 || chosen.length > 10} onClose={onClose} onSubmit={submit}>
      <Typography>Elige a personas que no dependan unas de otras. Se te pedirá confirmar la huella de cada una.</Typography>
      <Autocomplete
        multiple disableCloseOnSelect options={people} value={chosen} onChange={(_, v) => setChosen(v)} getOptionLabel={(p) => p.display_name} getOptionKey={(p) => p.user_id} isOptionEqualToValue={(a, b) => a.user_id === b.user_id}
        renderInput={(p) => <TextField {...p} label="Custodios" helperText="Entre 2 y 10 personas." autoFocus />}
      />
      <TextField select label="Cuántos hacen falta para recuperar" fullWidth value={need} onChange={(e) => setThreshold(Number(e.target.value))} helperText={need === chosen.length ? 'Si pierdes a uno solo, no se podrá recuperar.' : `Puedes perder a ${plural(chosen.length - need < 0 ? 0 : chosen.length - need, 'custodio')}.`}>
        {Array.from({ length: max - 1 }, (_, i) => i + 2).map((n) => <MenuItem key={n} value={n}>{n} de {Math.max(chosen.length, 2)}</MenuItem>)}
      </TextField>
    </FormDialog>
  );
}

function RequestDialog({ onClose }: { onClose: () => void }) {
  const org = useOrgId();
  const client = useQueryClient();
  const [reason, setReason] = useState('');
  const submit = async () => {
    await api('POST', `/orgs/${org}/recovery/requests`, { reason: reason.trim() });
    await client.invalidateQueries({ queryKey: ['quorum', org] });
    onClose();
    notify('Solicitud creada. Avisa a los custodios.');
  };
  return (
    <FormDialog title="Solicitar recuperación" submit="Enviar solicitud" disabled={!reason.trim()} onClose={onClose} onSubmit={submit}>
      <Typography>Los custodios la verán en sus avisos. Al reunir los fragmentos tendrás acceso de administrador a todos los entornos cubiertos.</Typography>
      <TextField label="Motivo" required autoFocus multiline fullWidth value={reason} onChange={(e) => setReason(e.target.value)} helperText="Queda en la auditoría." slotProps={{ htmlInput: { maxLength: 512 } }} />
    </FormDialog>
  );
}
