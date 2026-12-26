import { type KdfParams, masterSeed } from './argon2';
import type { Bytes } from './bytes';

export interface Request {
  password: string;
  salt: Bytes;
  kdf: KdfParams;
}

self.onmessage = (e: MessageEvent<Request>) => {
  masterSeed(e.data.password, e.data.salt, e.data.kdf).then(
    (seed) => self.postMessage({ seed }, { transfer: [seed.buffer] }),
    (err: unknown) => self.postMessage({ error: err instanceof Error ? err.message : 'Argon2id falló.' }),
  );
};
