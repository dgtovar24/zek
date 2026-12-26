import { argon2id } from 'hash-wasm';
import type { Bytes } from './bytes';

export interface KdfParams {
  memory_kib: number;
  iterations: number;
  parallelism: number;
}

export const defaultKdf: KdfParams = { memory_kib: 65536, iterations: 3, parallelism: 1 };

/**
 * Impide que un servidor malicioso rebaje el coste para atacar el AuthSecret
 * con un diccionario, o lo dispare para bloquear el navegador.
 */
export function checkKdf(k: KdfParams): void {
  const within = (v: number, lo: number, hi: number) => Number.isInteger(v) && v >= lo && v <= hi;
  if (!within(k.memory_kib, 65536, 1048576) || !within(k.iterations, 3, 20) || !within(k.parallelism, 1, 8)) {
    throw new Error('El servidor propone parámetros de Argon2id inseguros.');
  }
}

export async function masterSeed(password: string, salt: Bytes, k: KdfParams): Promise<Bytes> {
  checkKdf(k);
  const out = await argon2id({
    password: password.normalize('NFKC'),
    salt,
    memorySize: k.memory_kib,
    iterations: k.iterations,
    parallelism: k.parallelism,
    hashLength: 32,
    outputType: 'binary',
  });
  return new Uint8Array(out);
}
