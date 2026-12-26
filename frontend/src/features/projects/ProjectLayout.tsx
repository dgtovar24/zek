import LockPersonRounded from '@mui/icons-material/LockPersonRounded';
import { Button } from '@mui/material';
import { Link, Outlet, useOutletContext, useParams } from 'react-router';
import { ApiError } from '../../api/client';
import { useOrgId, useProject } from '../../api/hooks';
import type { Project } from '../../api/types';
import { Loaded, StateView } from '../../shared/ui/basics';

export const useProjectContext = (): Project => useOutletContext<Project>();

export default function ProjectLayout() {
  const { projectId = '' } = useParams();
  const query = useProject(useOrgId(), projectId);
  if (query.error instanceof ApiError && [400, 403, 404].includes(query.error.status)) {
    return (
      <StateView icon={LockPersonRounded} tone="error" title="No tienes acceso a este proyecto" action={<Button component={Link} to="/projects" variant="contained">Volver a Proyectos</Button>}>
        No existe, se eliminó o ya no formas parte de él.
      </StateView>
    );
  }
  return <Loaded query={query}>{(project) => <Outlet context={project} />}</Loaded>;
}
