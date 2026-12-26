import GppMaybeRounded from '@mui/icons-material/GppMaybeRounded';
import { Button, Dialog, DialogActions, DialogContent, DialogTitle, Stack, Typography } from '@mui/material';
import { Fingerprint } from '../shared/ui/basics';
import { type TrustRequest, useUi } from '../stores/ui';

const why: Record<TrustRequest['role'], (name: string) => string> = {
  signer: (n) => `${n} cifró para ti la clave de este entorno, y es la primera vez que ves su huella.`,
  recipient: (n) => `${n} va a recibir una clave cifrada por ti, y es la primera vez que ves su huella.`,
  quorum: (n) => `${n} creó la recuperación por quórum de la organización, y es la primera vez que ves su huella.`,
};

/** Única puerta de entrada a la lista de personas de confianza. */
export function TrustDialog() {
  const request = useUi((s) => s.trust[0]);
  const close = useUi((s) => s.closeTrust);
  if (!request) return null;
  const answer = (choice: 'verified' | 'seen' | null) => {
    close(request);
    request.answer(choice);
  };
  return (
    <Dialog open onClose={() => answer(null)} aria-labelledby="trust-title">
      <DialogTitle id="trust-title" sx={{ display: 'flex', gap: 1.5, alignItems: 'center' }}>
        <GppMaybeRounded color="warning" /> ¿Es realmente {request.username}?
      </DialogTitle>
      <DialogContent>
        <Stack sx={{ gap: 2 }}>
          <Typography>{why[request.role](request.username)}</Typography>
          <Fingerprint value={request.fingerprint} />
          <Typography>
            Pídele que te lea la suya, en persona o por llamada: la encuentra en «Claves y recuperación». Si las cifras no coinciden, cancela y avisa a quien administra el servidor.
          </Typography>
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={() => answer(null)}>Cancelar</Button>
        <Button onClick={() => answer('seen')}>Confiar sin comprobar</Button>
        <Button variant="contained" onClick={() => answer('verified')}>Coincide</Button>
      </DialogActions>
    </Dialog>
  );
}
