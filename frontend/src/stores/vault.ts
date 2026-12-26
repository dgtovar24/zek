import { create } from 'zustand';
import type { Identity } from '../crypto';

interface VaultState {
  /** Claves privadas no extraíbles. Sin persistencia: recargar las borra. */
  identity: Identity | null;
  lockedByIdle: boolean;
  unlock: (identity: Identity) => void;
  lock: (idle?: boolean) => void;
}

export const useVault = create<VaultState>((set) => ({
  identity: null,
  lockedByIdle: false,
  unlock: (identity) => set({ identity, lockedByIdle: false }),
  lock: (idle = false) => set({ identity: null, lockedByIdle: idle }),
}));

/** Identidad desbloqueada. Solo se usa detrás de la guarda de bóveda. */
export function requireIdentity(): Identity {
  const { identity } = useVault.getState();
  if (!identity) throw new Error('La bóveda está bloqueada.');
  return identity;
}
