import { QueryClient } from '@tanstack/react-query';
import { useVault } from '../stores/vault';
import { ApiError } from './client';

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      retry: (count, e) => count < 2 && e instanceof ApiError && (e.status === 0 || e.status >= 502),
    },
    // Las variables de una mutación pueden llevar secretos en claro.
    mutations: { gcTime: 0, networkMode: 'always' },
  },
});

/** Todo lo descifrado cuelga de esta clave para poder purgarlo de una vez. */
export const VAULT = 'vault';

export function lockVault(idle = false): void {
  queryClient.removeQueries({ queryKey: [VAULT] });
  queryClient.getMutationCache().clear();
  useVault.getState().lock(idle);
}

/** Olvida todo lo del usuario. La guarda de rutas lleva a /login. */
export function endSession(): void {
  lockVault();
  queryClient.removeQueries({ predicate: (q) => q.queryKey[0] !== 'me' });
  queryClient.setQueryData(['me'], null);
}
