import { Button, Dialog, DialogActions, DialogContent, DialogTitle, Link, Stack, Typography } from '@mui/material';
import { Link as RouterLink } from 'react-router';
import type { Environment } from '../../api/types';
import { CodeBlock } from '../../shared/ui/basics';
import { useProjectContext } from '../projects/ProjectLayout';
import { init, install, login, run } from '../tokens/snippets';

export function CliDialog({ env, onClose }: { env: Environment; onClose: () => void }) {
  const project = useProjectContext();
  return (
    <Dialog open onClose={onClose} maxWidth="md" fullWidth aria-labelledby="cli-title">
      <DialogTitle id="cli-title">Conectar la CLI</DialogTitle>
      <DialogContent>
        <Stack sx={{ gap: 2.5 }}>
          <Step n={1} text="Instala la CLI (una vez por equipo)"><CodeBlock label="Instalación" code={install.go} /></Step>
          <Step n={2} text="Inicia sesión. La contraseña se escribe en la terminal, nunca como argumento."><CodeBlock label="Inicio de sesión" code={login()} /></Step>
          <Step n={3} text={`En la carpeta de tu aplicación, elige ${project.name}`}><CodeBlock label="Inicialización" code={init} /></Step>
          <Step n={4} text={`Ejecuta tu aplicación con los secretos de ${env.name} en memoria`}><CodeBlock label="Ejecución" code={run(env.slug)} /></Step>
          <Typography variant="body2" color="textSecondary">
            ¿Es para un servidor o CI/CD? Usa un <Link component={RouterLink} to={`/projects/${project.id}/tokens`}>Service Token</Link>.
          </Typography>
        </Stack>
      </DialogContent>
      <DialogActions><Button onClick={onClose}>Cerrar</Button></DialogActions>
    </Dialog>
  );
}

function Step({ n, text, children }: { n: number; text: string; children: React.ReactNode }) {
  return (
    <Stack sx={{ gap: 1 }}>
      <Typography variant="subtitle2">{n}. {text}</Typography>
      {children}
    </Stack>
  );
}
