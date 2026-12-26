import { useEffect } from 'react';
import { lockVault } from '../../api/query';

const events = ['pointerdown', 'pointermove', 'keydown', 'wheel', 'touchstart'] as const;

/** Bloquea la bóveda tras unos minutos sin actividad y en todas las pestañas a la vez. */
export function useAutoLock(minutes: number): void {
  useEffect(() => {
    let last = Date.now();
    const channel = new BroadcastChannel('zek');
    // La marca de tiempo aguanta la suspensión del equipo; un setTimeout, no.
    const check = () => {
      if (Date.now() - last >= minutes * 60_000) lockVault(true);
    };
    const touch = () => {
      if (Date.now() - last < 1000) return;
      check(); // al volver tras la suspensión, primero se comprueba
      last = Date.now();
      channel.postMessage('active');
    };
    channel.onmessage = (e: MessageEvent<string>) => {
      if (e.data === 'active') last = Date.now();
      if (e.data === 'lock') lockVault();
    };
    for (const e of events) window.addEventListener(e, touch, { passive: true, capture: true });
    document.addEventListener('visibilitychange', check);
    const timer = setInterval(check, 5000);
    return () => {
      for (const e of events) window.removeEventListener(e, touch, { capture: true });
      document.removeEventListener('visibilitychange', check);
      clearInterval(timer);
      channel.close();
    };
  }, [minutes]);
}

/** Bloquea esta pestaña y avisa a las demás. */
export function lockEverywhere(): void {
  const channel = new BroadcastChannel('zek');
  channel.postMessage('lock');
  channel.close();
  lockVault();
}
