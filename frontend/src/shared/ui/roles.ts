import type { OrgRole, ProjectRole } from '../../api/types';

export const roleNames: Record<ProjectRole, string> = { admin: 'Admin', developer: 'Developer', viewer: 'Viewer' };
export const roleHelp: Record<ProjectRole, string> = {
  admin: 'Gestiona el proyecto y accede a todos sus entornos.',
  developer: 'Lee y edita secretos en los entornos que elijas.',
  viewer: 'Solo lee secretos en los entornos que elijas.',
};
export const orgRoleNames: Record<OrgRole, string> = { admin: 'Admin de la organización', member: 'Miembro' };
