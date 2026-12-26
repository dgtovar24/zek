import ExploreOffRounded from '@mui/icons-material/ExploreOffRounded';
import ReportRounded from '@mui/icons-material/ReportRounded';
import { Box, Button } from '@mui/material';
import { Link } from 'react-router';
import { StateView } from '../shared/ui/basics';

export function NotFound() {
  return (
    <StateView icon={ExploreOffRounded} title="Aquí no hay nada" action={<Button component={Link} to="/projects" variant="contained">Volver a Proyectos</Button>}>
      La página no existe, se movió o no tienes acceso a ella.
    </StateView>
  );
}

/** Último recurso. No muestra el error original: podría contener datos. */
export function RouteError() {
  return (
    <Box sx={{ minHeight: '100dvh', display: 'grid', placeItems: 'center' }}>
      <StateView icon={ReportRounded} tone="error" title="Algo ha fallado en esta pantalla" action={<Button variant="contained" onClick={() => location.assign('/projects')}>Recargar Zek</Button>}>
        Puede que haya una versión nueva. Al recargar tendrás que desbloquear la bóveda otra vez.
      </StateView>
    </Box>
  );
}
