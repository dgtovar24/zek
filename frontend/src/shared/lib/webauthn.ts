import { type Bytes, fromBase64Url, prfInput, toBase64Url } from '../../crypto';

interface Descriptor {
  id: string;
  type: 'public-key';
  transports?: AuthenticatorTransport[];
}

/** Opciones tal como las envía el servidor, con los bytes en base64url. */
export interface CreateOptions extends Omit<PublicKeyCredentialCreationOptions, 'challenge' | 'user' | 'excludeCredentials'> {
  challenge: string;
  user: { id: string; name: string; displayName: string };
  excludeCredentials?: Descriptor[];
}
export interface GetOptions extends Omit<PublicKeyCredentialRequestOptions, 'challenge' | 'allowCredentials'> {
  challenge: string;
  allowCredentials?: Descriptor[];
}

export interface Assertion {
  response: unknown;
  credentialId: string;
  /** Material secreto: se queda en este navegador. */
  prf: Bytes | null;
}

export const passkeysSupported = (): boolean => typeof PublicKeyCredential === 'function';

const descriptors = (list?: Descriptor[]): PublicKeyCredentialDescriptor[] => (list ?? []).map((d) => ({ ...d, id: fromBase64Url(d.id) }));
const encode = (b: ArrayBuffer | null): string | undefined => (b ? toBase64Url(new Uint8Array(b)) : undefined);
const extensions = { prf: { eval: { first: prfInput } } };

function prfOf(c: PublicKeyCredential): Bytes | null {
  const first = c.getClientExtensionResults().prf?.results?.first;
  if (!first) return null;
  return first instanceof ArrayBuffer ? new Uint8Array(first) : new Uint8Array(first.buffer, first.byteOffset, first.byteLength).slice();
}

async function ceremony(run: () => Promise<Credential | null>): Promise<PublicKeyCredential> {
  try {
    const c = await run();
    if (c instanceof PublicKeyCredential) return c;
  } catch (e) {
    if (e instanceof DOMException && e.name === 'InvalidStateError') throw new Error('Esa passkey ya está registrada en tu cuenta.', { cause: e });
  }
  throw new Error('No se completó la verificación con la passkey.');
}

// Las respuestas se construyen campo a campo: PublicKeyCredential.toJSON()
// incluye la salida de PRF, que abre la bóveda y nunca debe llegar al servidor.

export async function createPasskey(o: CreateOptions): Promise<Assertion> {
  const c = await ceremony(() =>
    navigator.credentials.create({
      publicKey: { ...o, challenge: fromBase64Url(o.challenge), user: { ...o.user, id: fromBase64Url(o.user.id) }, excludeCredentials: descriptors(o.excludeCredentials), extensions },
    }),
  );
  const r = c.response as AuthenticatorAttestationResponse;
  const response = {
    id: c.id,
    rawId: encode(c.rawId),
    type: c.type,
    clientExtensionResults: {},
    response: { clientDataJSON: encode(r.clientDataJSON), attestationObject: encode(r.attestationObject), transports: r.getTransports() },
  };
  return { response, credentialId: c.id, prf: prfOf(c) };
}

export async function getPasskey(o: GetOptions): Promise<Assertion> {
  const c = await ceremony(() =>
    navigator.credentials.get({ publicKey: { ...o, challenge: fromBase64Url(o.challenge), allowCredentials: descriptors(o.allowCredentials), extensions } }),
  );
  const r = c.response as AuthenticatorAssertionResponse;
  const response = {
    id: c.id,
    rawId: encode(c.rawId),
    type: c.type,
    clientExtensionResults: {},
    response: {
      clientDataJSON: encode(r.clientDataJSON),
      authenticatorData: encode(r.authenticatorData),
      signature: encode(r.signature),
      userHandle: encode(r.userHandle),
    },
  };
  return { response, credentialId: c.id, prf: prfOf(c) };
}
