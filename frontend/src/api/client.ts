/** Error devuelto por la API, con un mensaje que se puede mostrar. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

/** Token CSRF de la sesión. Vive solo en esta variable. */
let csrf = '';
let onUnauthorized: () => void = () => undefined;

export const setCsrf = (v: string): void => { csrf = v; };
export const setUnauthorizedHandler = (fn: () => void): void => { onUnauthorized = fn; };

async function send(method: string, path: string, body?: unknown): Promise<Response> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  if (method !== 'GET' && csrf) headers['X-CSRF-Token'] = csrf;
  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`, {
      method,
      headers,
      credentials: 'same-origin',
      cache: 'no-store',
      ...(body !== undefined && { body: JSON.stringify(body) }),
    });
  } catch {
    throw new ApiError(0, 'offline', 'No hay conexión con el servidor.');
  }
  if (!res.ok) {
    const e = (await res.json().catch(() => ({}))) as { error?: string; message?: string };
    const err = new ApiError(res.status, e.error ?? 'internal', e.message ?? 'El servidor no pudo responder.');
    if (path !== '/me' && (err.code === 'unauthorized' || err.code === 'session_expired')) onUnauthorized();
    throw err;
  }
  return res;
}

export async function api<T = void>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await send(method, path, body);
  if (res.status === 204) return undefined as T;
  const data = (await res.json()) as T;
  if (data && typeof data === 'object' && 'csrf' in data && typeof data.csrf === 'string') csrf = data.csrf;
  return data;
}

export async function download(path: string): Promise<{ blob: Blob; name: string }> {
  const res = await send('GET', path);
  const name = /filename="([^"]+)"/.exec(res.headers.get('Content-Disposition') ?? '')?.[1] ?? 'zek';
  return { blob: await res.blob(), name };
}

export const messageOf = (e: unknown): string => (e instanceof Error ? e.message : 'Algo salió mal.');
