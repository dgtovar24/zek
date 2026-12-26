import { useQueryClient } from '@tanstack/react-query';
import { envKey, useOrgId, useRefreshProject } from '../../api/hooks';
import type { Environment } from '../../api/types';
import { type Changes, openEnvironment, type OpenEnvironment, saveSecrets } from '../../api/vault';
import { useProjectContext } from '../projects/ProjectLayout';
import { size } from './logic';

/** Lectura y escritura de cualquier entorno del proyecto abierto. */
export function useWriter() {
  const org = useOrgId();
  const project = useProjectContext();
  const client = useQueryClient();
  const refresh = useRefreshProject(org, project.id);

  const open = (env: Environment): Promise<OpenEnvironment> =>
    client.query({ queryKey: envKey(org, project.id, env.id), queryFn: () => openEnvironment(org, project.id, env.id), staleTime: 5 * 60_000 });

  /**
   * Aplica cambios en uno o varios entornos y devuelve cuántos hubo. Cada entorno
   * es atómico. Si alguien se adelantó, falla y se recarga para poder reintentar.
   */
  const apply = async (envs: Environment[], changes: (o: OpenEnvironment, env: Environment) => Changes): Promise<number> => {
    let total = 0;
    try {
      const opened = await Promise.all(envs.map(async (env) => ({ env, vault: await open(env) })));
      const jobs = opened.map(({ env, vault }) => ({ env, vault, c: changes(vault, env) })).filter((j) => size(j.c) > 0);
      for (const { env, vault, c } of jobs) {
        await saveSecrets(vault, { ...c, ...(env.protected && { confirm: env.slug }) });
        total += size(c);
      }
    } finally {
      await refresh();
    }
    return total;
  };

  return { open, apply };
}
