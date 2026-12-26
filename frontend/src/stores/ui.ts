import { create } from 'zustand';

export type ThemeMode = 'auto' | 'light' | 'dark';

export interface TrustRequest {
  /** Quién es: 'signer' me dio una clave; 'recipient' va a recibirla. */
  role: 'signer' | 'recipient' | 'quorum';
  username: string;
  fingerprint: string;
  answer: (choice: 'verified' | 'seen' | null) => void;
}

interface UiState {
  orgId: string | null;
  /** Token de la invitación abierta, y la huella que viajó con el enlace. */
  invite: { token: string; anchor: string } | null;
  trust: TrustRequest[];
  theme: ThemeMode;
  toast: { id: number; text: string; severity: 'info' | 'error' } | null;
  paletteOpen: boolean;
  setOrg: (id: string | null) => void;
  setInvite: (invite: UiState['invite']) => void;
  askTrust: (request: TrustRequest) => void;
  closeTrust: (request: TrustRequest) => void;
  setTheme: (mode: ThemeMode) => void;
  notify: (text: string, severity?: 'info' | 'error') => void;
  closeToast: () => void;
  setPalette: (open: boolean) => void;
}

export const useUi = create<UiState>((set) => ({
  orgId: null,
  invite: null,
  trust: [],
  theme: 'auto',
  toast: null,
  paletteOpen: false,
  setOrg: (orgId) => set({ orgId }),
  setInvite: (invite) => set({ invite }),
  askTrust: (request) => set((s) => ({ trust: [...s.trust, request] })),
  closeTrust: (request) => set((s) => ({ trust: s.trust.filter((t) => t !== request) })),
  setTheme: (theme) => {
    if (theme === 'auto') delete document.documentElement.dataset.theme;
    else document.documentElement.dataset.theme = theme;
    set({ theme });
  },
  notify: (text, severity = 'info') => set({ toast: { id: Date.now(), text, severity } }),
  closeToast: () => set({ toast: null }),
  setPalette: (paletteOpen) => set({ paletteOpen }),
}));

export const notify = (text: string, severity?: 'info' | 'error'): void => useUi.getState().notify(text, severity);
