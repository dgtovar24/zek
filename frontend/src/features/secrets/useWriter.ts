import { useQueryClient } from '@tanstack/react-query';
import { envKey, useOrgId, useRefreshProject } from '../../api/hooks';
import type { Environment } from '../../api/types';
import { type Changes, openEnvironment, type OpenEnvironment, proposeSecrets, saveSecrets } from '../../api/vault';
import { plural } from '../../shared/lib/format';
import type { Confirmations } from '../../shared/ui/env';
import { notify } from '../../stores/ui';
import { useProjectContext } from '../projects/ProjectLayout';
import { size } from './logic';

export interface Outcome {
  /** Cambios ya guardados. */
  saved: number;
  /** Cambios que esperan a que otra persona los apruebe. */
  proposed: number;
}

/** Cuenta lo que pasó, sin dar por hecho lo que solo se ha propuesto. */
export function announce({ saved, proposed }: Outcome, done: (n: number) => string, nothing = 'No había nada que cambiar.'): void {
  const waiting = `Propuesta enviada con ${plural(proposed, 'cambio')}: se aplicará cuando la apruebe otra persona.`;
  notify(saved && proposed ? `${done(saved)} ${waiting}` : proposed ? waiting : saved ? done(saved) : nothing);
}

/** Lectura y escritura de cualquier entorno del proyecto abierto. */
export function useWriter() {
  const org = useOrgId();
  const project = useProjectContext();
  const client = useQueryClient();
  const refresh = useRefreshProject(org, project.id);

  const open = (env: Environment): Promise<OpenEnvironment> =>
    client.query({ queryKey: envKey(org, project.id, env.id), queryFn: () => openEnvironment(org, project.id, env.id), staleTime: 5 * 60_000 });

  /**
   * Guarda cambios en uno o varios entornos, o los propone donde haga falta
   * aprobación. Cada entorno es atómico. Si alguien se adelantó, falla y se
   * recarga para poder reintentar.
   */
  const apply = async (envs: Environment[], changes: (o: OpenEnvironment, env: Environment) => Changes, answers: Confirmations): Promise<Outcome> => {
    const out: Outcome = { saved: 0, proposed: 0 };
    try {
      const opened = await Promise.all(envs.map(async (env) => ({ env, vault: await open(env) })));
      const jobs = opened.map(({ env, vault }) => ({ env, vault, c: changes(vault, env) })).filter((j) => size(j.c) > 0);
      for (const { env, vault, c } of jobs) {
        if (env.require_approval) {
          await proposeSecrets(vault, c, answers[env.id]?.trim() ?? '');
          out.proposed += size(c);
        } else {
          await saveSecrets(vault, c, answers[env.id] ?? '');
          out.saved += size(c);
        }
      }
    } finally {
      await refresh();
    }
    return out;
  };

  return { open, apply };
}
