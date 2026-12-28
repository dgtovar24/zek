import { createBrowserRouter, Navigate } from 'react-router';
import { AppShell } from './AppShell';
import { AuthGuard, GuestOnly, LockedOnly, VaultUnlockedGuard } from './guards';
import { NotFound, RouteError } from './states';

/** Carga diferida: cada página es un archivo aparte. */
const page = (load: () => Promise<{ default: React.ComponentType }>) => ({ lazy: async () => ({ Component: (await load()).default }) });

export const router = createBrowserRouter([
  {
    ErrorBoundary: RouteError,
    HydrateFallback: () => null,
    children: [
      {
        Component: GuestOnly,
        children: [
          { path: 'login', ...page(() => import('../features/auth/LoginPage')) },
          { path: 'recover', ...page(() => import('../features/auth/RecoverPage')) },
        ],
      },
      // Fuera de GuestOnly: al terminar el alta la sesión ya existe, pero falta enseñar el Recovery Kit.
      { path: 'register', ...page(() => import('../features/auth/RegisterPage')) },
      { path: 'setup', ...page(() => import('../features/auth/RegisterPage').then((m) => ({ default: m.SetupPage }))) },
      { path: 'invite', ...page(() => import('../features/auth/InvitePage')) },
      { path: 'invite/:token', ...page(() => import('../features/auth/InvitePage')) },
      {
        Component: AuthGuard,
        children: [
          { Component: LockedOnly, children: [{ path: 'unlock', ...page(() => import('../features/auth/UnlockPage')) }] },
          {
            Component: VaultUnlockedGuard,
            children: [
              {
                Component: AppShell,
                children: [
                  { index: true, element: <Navigate to="/projects" replace /> },
                  { path: 'projects', ...page(() => import('../features/projects/ProjectsPage')) },
                  {
                    path: 'projects/:projectId',
                    ...page(() => import('../features/projects/ProjectLayout')),
                    children: [
                      { index: true, element: <Navigate to="secrets" replace /> },
                      { path: 'secrets', ...page(() => import('../features/secrets/SecretsPage')) },
                      { path: 'compare', ...page(() => import('../features/secrets/ComparePage')) },
                      { path: 'changes', ...page(() => import('../features/changes/ChangesPage')) },
                      { path: 'environments', ...page(() => import('../features/environments/EnvironmentsPage')) },
                      { path: 'members', ...page(() => import('../features/members/MembersPage')) },
                      { path: 'tokens', ...page(() => import('../features/tokens/TokensPage')) },
                      { path: 'audit-logs', ...page(() => import('../features/audit/AuditPage')) },
                    ],
                  },
                  { path: 'org/audit-logs', ...page(() => import('../features/audit/AuditPage')) },
                  { path: 'security/keys', ...page(() => import('../features/settings/KeysPage')) },
                  { path: 'settings/account', ...page(() => import('../features/settings/AccountPage')) },
                  { path: 'settings/organization', ...page(() => import('../features/settings/OrganizationPage')) },
                  { path: '*', Component: NotFound },
                ],
              },
            ],
          },
        ],
      },
    ],
  },
]);
