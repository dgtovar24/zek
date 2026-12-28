import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useUi } from '../stores/ui';
import { api, ApiError } from './client';
import { VAULT } from './query';
import type { Invitation, Me, Member, Org, OrgMember, OrgSummary, Person, Project, ProjectSummary, Quorum } from './types';
import { checkPerson, KeyChangedError, loadPersonal, openEnvironment } from './vault';

/** null significa que no hay sesión iniciada. */
export const loadMe = (): Promise<Me | null> =>
  api<Me>('GET', '/me').catch((e: unknown) => {
    if (e instanceof ApiError && e.status === 401) return null;
    throw e;
  });

export const useMe = () => useQuery({ queryKey: ['me'], queryFn: loadMe, staleTime: 60_000 });

/** Persona autenticada, dentro de las rutas protegidas. */
export function useUser(): Me {
  const { data } = useMe();
  if (!data) throw new Error('useUser fuera de una ruta autenticada');
  return data;
}

export function useCurrentOrg(): OrgSummary | null {
  const me = useUser();
  const chosen = useUi((s) => s.orgId) ?? me.last_org_id;
  return me.orgs.find((o) => o.id === chosen) ?? me.orgs[0] ?? null;
}

export function useOrgId(): string {
  const org = useCurrentOrg();
  if (!org) throw new Error('Sin organización');
  return org.id;
}

export const useOrg = (org: string) => useQuery({ queryKey: ['org', org], queryFn: () => api<Org>('GET', `/orgs/${org}`) });
export const useOrgMembers = (org: string, enabled = true) =>
  useQuery({ queryKey: ['org-members', org], queryFn: () => api<OrgMember[]>('GET', `/orgs/${org}/members`), enabled });
export const useProjects = (org: string | undefined) =>
  useQuery({ queryKey: ['projects', org], queryFn: () => api<ProjectSummary[]>('GET', `/orgs/${org ?? ''}/projects`), enabled: !!org });
export const useProject = (org: string, id: string) =>
  useQuery({ queryKey: ['project', org, id], queryFn: () => api<Project>('GET', `/orgs/${org}/projects/${id}`) });
export const useMembers = (org: string, project: string, enabled = true) =>
  useQuery({ queryKey: ['members', org, project], queryFn: () => api<Member[]>('GET', `/orgs/${org}/projects/${project}/members`), enabled });
export const useQuorum = (org: string | undefined) =>
  useQuery({ queryKey: ['quorum', org], queryFn: () => api<Quorum | { enabled: false }>('GET', `/orgs/${org ?? ''}/recovery`), enabled: !!org });

export const useInvitations = (org: string, project?: string, enabled = true) =>
  useQuery({ queryKey: ['invitations', org, project ?? null], queryFn: () => api<Invitation[]>('GET', `/orgs/${org}/invitations${project ? `?project_id=${project}` : ''}`), enabled });

/** Qué se sabe de la clave pública de alguien. «changed» es una alarma. */
export const useTrust = (p: Person) =>
  useQuery({
    queryKey: [VAULT, 'trust', p.user_id, p.enc_public_key, p.sign_public_key],
    queryFn: () =>
      checkPerson(p).catch((e: unknown) => {
        if (e instanceof KeyChangedError) return 'changed' as const;
        throw e;
      }),
  });

export const envKey = (org: string, project: string, env: string) => [VAULT, 'env', org, project, env] as const;

export const useEnvironment = (org: string, project: string, env: string | undefined, enabled = true) =>
  useQuery({
    queryKey: envKey(org, project, env ?? ''),
    queryFn: () => openEnvironment(org, project, env ?? ''),
    enabled: enabled && !!env,
    staleTime: 5 * 60_000,
    refetchOnWindowFocus: false,
    structuralSharing: false,
  });

const personalKey = (org: string, project: string, env: string) => [VAULT, 'personal', org, project, env] as const;

export const usePersonal = (org: string, project: string, env: string) =>
  useQuery({ queryKey: personalKey(org, project, env), queryFn: () => loadPersonal(org, project, env), staleTime: 5 * 60_000, refetchOnWindowFocus: false });

/** Refresca todo lo que muestra datos de un proyecto. */
export function useRefreshProject(org: string, project: string) {
  const client = useQueryClient();
  return async () => {
    await Promise.all(
      [['project', org, project], ['projects', org], ['members', org, project], ['tokens', org, project], ['invitations', org], ['quorum', org], [VAULT, 'env', org, project], [VAULT, 'personal', org, project], [VAULT, 'changes', org, project], [VAULT, 'trash', org, project]].map((queryKey) =>
        client.invalidateQueries({ queryKey }),
      ),
    );
  };
}
