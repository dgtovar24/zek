import { useUser } from '../../api/hooks';
import { notify } from '../../stores/ui';

// Vive fuera de los componentes: cambiar de página no cancela la limpieza.
let timer: ReturnType<typeof setTimeout> | undefined;
let pending: string | null = null;

async function canRead(): Promise<boolean> {
  try {
    return (await navigator.permissions.query({ name: 'clipboard-read' as PermissionName })).state === 'granted';
  } catch {
    return false;
  }
}

async function wipe(): Promise<void> {
  if (pending === null) return;
  if (!document.hasFocus()) {
    // El navegador solo deja escribir en el portapapeles con la ventana activa.
    window.addEventListener('focus', () => void wipe(), { once: true });
    return;
  }
  const secret = pending;
  pending = null;
  try {
    if ((await canRead()) && (await navigator.clipboard.readText()) !== secret) return;
    await navigator.clipboard.writeText('');
  } catch {
    // Sin permiso no se puede hacer más.
  }
}

// Si después se copia otra cosa en Zek, no hay nada que limpiar.
document.addEventListener('copy', () => (pending = null));

export async function copyText(text: string, message = 'Copiado'): Promise<void> {
  try {
    await navigator.clipboard.writeText(text);
    pending = null;
    notify(message);
  } catch {
    notify('El navegador no permitió copiar.', 'error');
  }
}

/** Copia un secreto y programa la limpieza del portapapeles. */
export function useCopySecret(): (value: string, name: string) => Promise<void> {
  const seconds = useUser().clipboard_seconds;
  return async (value, name) => {
    try {
      await navigator.clipboard.writeText(value);
    } catch {
      notify('El navegador no permitió copiar.', 'error');
      return;
    }
    clearTimeout(timer);
    pending = value;
    timer = setTimeout(() => void wipe(), seconds * 1000);
    notify(`${name} copiado. El portapapeles se vaciará en ${seconds} s.`);
  };
}
