import type { KdfParams } from '../crypto';

/** []byte de Go: base64 estándar. */
export type B64 = string;
export type OrgRole = 'admin' | 'member';
export type ProjectRole = 'admin' | 'developer' | 'viewer';

export interface OrgSummary {
  id: string;
  name: string;
  role: OrgRole;
  blocked: 'mfa_required' | 'ip_blocked' | 'session_expired' | null;
}

export interface Person {
  user_id: string;
  username: string;
  display_name: string;
  enc_public_key: B64;
  sign_public_key: B64;
  identity_signature: B64;
}

export interface Me {
  id: string;
  username: string;
  display_name: string;
  created_at: string;
  enc_public_key: B64;
  sign_public_key: B64;
  identity_signature: B64;
  client_salt: B64;
  kdf: KdfParams;
  wrapped_keys: B64;
  recovery_created_at: string;
  is_instance_admin: boolean;
  totp_enabled: boolean;
  backup_codes_left: number;
  passkeys: number;
  auto_lock_minutes: 5 | 15 | 30 | 60;
  clipboard_seconds: 15 | 30 | 60;
  last_org_id: string | null;
  orgs: OrgSummary[];
  csrf: string;
  session: { id: string; mfa: boolean; expires_at: string };
}

export interface Org {
  id: string;
  name: string;
  role: OrgRole;
  require_mfa: boolean;
  session_max_minutes: number;
  ip_allowlist: string[];
  created_at: string;
  your_ip: string;
}

export interface OrgMember extends Person {
  role: OrgRole;
  created_at: string;
  has_mfa?: boolean;
}

export interface ProjectSummary {
  id: string;
  name: string;
  description: string;
  created_at: string;
  updated_at: string;
  role: ProjectRole;
  is_member: boolean;
  environments: number;
  secrets: number;
  members: number;
  pending_keys?: number;
  rotations?: number;
  /** Propuestas de cambio abiertas. */
  changes: number;
}

export interface Environment {
  id: string;
  name: string;
  slug: string;
  protected: boolean;
  /** Otra persona tiene que aprobar cada cambio. */
  require_approval: boolean;
  changes: number;
  key_version: number;
  rotation_required: boolean;
  secrets: number;
  has_key: boolean;
  can_write: boolean;
}

export interface Project {
  id: string;
  name: string;
  description: string;
  created_at: string;
  updated_at: string;
  role: ProjectRole;
  is_member: boolean;
  environments: Environment[];
}

export interface EnvGrant {
  environment_id: string;
  can_write: boolean;
}

export interface Member extends Person {
  role: ProjectRole;
  created_at: string;
  env_access: EnvGrant[];
  keys: string[];
}

export interface Signer {
  id: string;
  username: string;
  enc_public_key: B64;
  sign_public_key: B64;
}

export interface WrapDto {
  key_version: number;
  ephemeral_key: B64;
  ciphertext: B64;
  signature: B64;
  signer: Signer;
}

export interface SecretDto {
  id: string;
  version: number;
  key_version: number;
  ciphertext: B64;
  author: string;
  author_type: 'user' | 'token';
  created_at: string;
  updated_at: string;
}

export interface VersionDto {
  version: number;
  key_version: number;
  ciphertext: B64;
  author: string;
  author_type: 'user' | 'token';
  created_at: string;
}

export interface TrashDto {
  id: string;
  version: number;
  ciphertext: B64;
  deleted_at: string;
  deleted_by: string;
  purge_at: string;
}

export interface PersonalDto {
  /** 0 si no hay ninguno; entonces faltan los demás campos. */
  version: number;
  ephemeral_key: B64;
  ciphertext: B64;
  signature: B64;
}

export interface BatchDto {
  key_version: number;
  confirm: string;
  create: { id: string; ciphertext: B64 }[] | null;
  update: { id: string; version: number; ciphertext: B64 }[] | null;
  delete: string[] | null;
  restore: string[] | null;
}

export interface ChangeDto {
  id: string;
  key_version: number;
  note: B64 | null;
  batch: BatchDto;
  proposed_by: string;
  proposed_name: string;
  created_at: string;
}

export interface Invitation {
  id: string;
  username: string;
  org_role: OrgRole;
  project_id: string | null;
  project_role: ProjectRole | null;
  created_at: string;
  expires_at: string;
  invited_by: string | null;
}

export interface ServiceToken {
  id: string;
  public_id: string;
  environment_id: string;
  name: string;
  can_write: boolean;
  ip_allowlist: string[];
  created_at: string;
  expires_at: string;
  last_used_at: string | null;
  created_by: string | null;
  survives_rotation: boolean;
}

export interface AuditEvent {
  id: string;
  seq: number;
  created_at: string;
  actor_type: 'user' | 'token' | 'system';
  actor_id: string | null;
  actor_name: string;
  action: string;
  resource_type: string;
  resource_id: string;
  project_id: string | null;
  environment_id: string | null;
  ip: string;
  source: 'web' | 'cli' | 'token' | 'system';
  user_agent: string;
  metadata: Record<string, unknown>;
  prev_hash: B64;
  hash: B64;
}

export interface Session {
  id: string;
  source: 'web' | 'cli';
  ip: string;
  user_agent: string;
  mfa: boolean;
  created_at: string;
  last_seen: string;
  expires_at: string;
  current: boolean;
}

export interface Passkey {
  id: string;
  credential_id: B64;
  name: string;
  created_at: string;
  last_used_at: string | null;
  prf_keys: B64 | null;
}

export interface Pin {
  subject_id: string;
  public_keys: B64;
  verified: boolean;
  signature: B64;
}

export interface Quorum {
  enabled: true;
  id: string;
  public_key: B64;
  threshold: number;
  shares: number;
  signature: B64;
  created_at: string;
  created_by: Signer;
  custodians: { user_id: string; username: string; display_name: string }[];
  is_custodian: boolean;
  requests: (Person & { id: string; reason: string; created_at: string; approvals: number; approved_by_me: boolean })[];
  uncovered: { environment_id: string; project_id: string; key_version: number }[];
}
