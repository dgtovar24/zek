import { type KdfParams, masterSeed } from './argon2';
import type { Bytes } from './bytes';
import { deriveBytes, deriveKey } from './primitives';

export interface PasswordKeys {
  /** No extraíble. Nunca abandona el dispositivo. */
  masterKey: CryptoKey;
  /** Lo único que recibe el servidor. */
  authSecret: Bytes;
}

/** Ejecuta Argon2id en un worker de un solo uso, que muere con su memoria. */
function seedInWorker(password: string, salt: Bytes, kdf: KdfParams): Promise<Bytes> {
  const worker = new Worker(new URL('./argon2.worker.ts', import.meta.url), { type: 'module' });
  return new Promise<Bytes>((resolve, reject) => {
    worker.onmessage = (e: MessageEvent<{ seed?: Bytes; error?: string }>) =>
      e.data.seed ? resolve(e.data.seed) : reject(new Error(e.data.error));
    worker.onerror = () => reject(new Error('No se pudo calcular Argon2id en este navegador.'));
    worker.postMessage({ password, salt, kdf });
  }).finally(() => worker.terminate());
}

export async function derivePassword(password: string, salt: Bytes, kdf: KdfParams): Promise<PasswordKeys> {
  const seed = await (typeof Worker === 'undefined' ? masterSeed : seedInWorker)(password, salt, kdf);
  try {
    const [masterKey, authSecret] = await Promise.all([
      deriveKey(seed, 'zek-v1-master-enc'),
      deriveBytes(seed, 'zek-v1-server-auth'),
    ]);
    return { masterKey, authSecret };
  } finally {
    seed.fill(0);
  }
}
