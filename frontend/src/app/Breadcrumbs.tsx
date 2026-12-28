import NavigateNextRounded from '@mui/icons-material/NavigateNextRounded';
import { Breadcrumbs as MuiBreadcrumbs, Link, Typography } from '@mui/material';
import { Link as RouterLink, useLocation, useParams } from 'react-router';
import { useCurrentOrg, useProjects } from '../api/hooks';

const names: Record<string, string> = {
  secrets: 'Secretos', environments: 'Entornos', members: 'Miembros y accesos', tokens: 'Service Tokens y CLI', 'audit-logs': 'Auditoría',
  compare: 'Comparar entornos', changes: 'Propuestas',
  keys: 'Claves y recuperación', account: 'Tu cuenta', organization: 'Organización',
};

export function Breadcrumbs() {
  const { projectId } = useParams();
  const { pathname } = useLocation();
  const org = useCurrentOrg();
  const project = useProjects(org?.id).data?.find((p) => p.id === projectId);
  const last = names[pathname.split('/').at(-1) ?? ''];
  return (
    <MuiBreadcrumbs separator={<NavigateNextRounded fontSize="small" />} aria-label="Ruta" sx={{ '& ol': { flexWrap: 'nowrap' }, '& li': { minWidth: 0 }, '& li:not(:last-of-type)': { display: { xs: 'none', sm: 'block' } }, '& li[aria-hidden]': { display: { xs: 'none', sm: 'flex' } } }}>
      {org && <Link component={RouterLink} to="/projects" color="inherit" variant="body2" noWrap>{org.name}</Link>}
      {project && <Link component={RouterLink} to={`/projects/${project.id}/secrets`} color="inherit" variant="body2" noWrap>{project.name}</Link>}
      <Typography variant="body2" color="textPrimary" noWrap aria-current="page">{last ?? 'Proyectos'}</Typography>
    </MuiBreadcrumbs>
  );
}
