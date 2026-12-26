-- +goose Up

-- Contexto de seguridad de cada transacción. Lo fija el servidor con
-- set_config(..., true), equivalente a SET LOCAL.
-- +goose StatementBegin
CREATE FUNCTION app_org() RETURNS uuid LANGUAGE sql STABLE AS
$$ SELECT nullif(current_setting('app.current_org_id', true), '')::uuid $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION app_user() RETURNS uuid LANGUAGE sql STABLE AS
$$ SELECT nullif(current_setting('app.current_user_id', true), '')::uuid $$;
-- +goose StatementEnd
-- Prueba de posesión para búsquedas previas a conocer la organización
-- (hash de invitación o identificador público de un Service Token).
-- +goose StatementBegin
CREATE FUNCTION app_lookup() RETURNS text LANGUAGE sql STABLE AS
$$ SELECT nullif(current_setting('app.lookup_key', true), '') $$;
-- +goose StatementEnd

-- ---------------------------------------------------------------- Identidad
CREATE TABLE users (
    id                  uuid PRIMARY KEY,
    username            text NOT NULL UNIQUE CHECK (username = lower(username) AND length(username) BETWEEN 3 AND 128),
    display_name        text NOT NULL CHECK (length(display_name) BETWEEN 1 AND 128),
    client_salt         bytea NOT NULL CHECK (octet_length(client_salt) = 32),
    kdf_memory_kib      integer NOT NULL CHECK (kdf_memory_kib >= 65536),
    kdf_iterations      integer NOT NULL CHECK (kdf_iterations >= 3),
    kdf_parallelism     integer NOT NULL CHECK (kdf_parallelism >= 1),
    auth_hash           text NOT NULL,
    enc_public_key      bytea NOT NULL CHECK (octet_length(enc_public_key) = 32),
    sign_public_key     bytea NOT NULL CHECK (octet_length(sign_public_key) = 32),
    identity_signature  bytea NOT NULL CHECK (octet_length(identity_signature) = 64),
    wrapped_keys        bytea NOT NULL,
    recovery_keys       bytea NOT NULL,
    recovery_created_at timestamptz NOT NULL DEFAULT now(),
    is_instance_admin   boolean NOT NULL DEFAULT false,
    totp_secret         bytea,
    totp_enabled_at     timestamptz,
    auto_lock_minutes   integer NOT NULL DEFAULT 15 CHECK (auto_lock_minutes IN (5, 15, 30, 60)),
    clipboard_seconds   integer NOT NULL DEFAULT 30 CHECK (clipboard_seconds IN (15, 30, 60)),
    last_org_id         uuid,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);
COMMENT ON COLUMN users.wrapped_keys IS 'Claves privadas X25519 y Ed25519 cifradas con la MasterKey en el cliente';
COMMENT ON COLUMN users.recovery_keys IS 'Las mismas claves cifradas con la RecoveryKey en el cliente';
COMMENT ON COLUMN users.totp_secret IS 'Cifrado en reposo con una clave derivada del secreto del servidor';

CREATE TABLE totp_backup_codes (
    user_id   uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    code_hash bytea NOT NULL,
    PRIMARY KEY (user_id, code_hash)
);

CREATE TABLE webauthn_credentials (
    id             uuid PRIMARY KEY,
    user_id        uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    credential_id  bytea NOT NULL UNIQUE,
    name           text NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    credential     jsonb NOT NULL,
    prf_keys       bytea,
    created_at     timestamptz NOT NULL DEFAULT now(),
    last_used_at   timestamptz
);
CREATE INDEX ON webauthn_credentials (user_id);
COMMENT ON COLUMN webauthn_credentials.prf_keys IS 'Claves privadas cifradas con la salida PRF de la passkey; el servidor no puede abrirlas';

-- Huellas fijadas (TOFU). La firma es del propio dueño, así que el servidor
-- no puede alterar una huella sin que el cliente lo detecte.
CREATE TABLE identity_pins (
    owner_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    subject_id  uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    public_keys bytea NOT NULL CHECK (octet_length(public_keys) = 64),
    verified    boolean NOT NULL,
    signature   bytea NOT NULL CHECK (octet_length(signature) = 64),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_id, subject_id)
);

-- ------------------------------------------------------------ Organizaciones
CREATE TABLE organizations (
    id                  uuid PRIMARY KEY,
    name                text NOT NULL CHECK (length(name) BETWEEN 1 AND 128),
    require_mfa         boolean NOT NULL DEFAULT false,
    session_max_minutes integer NOT NULL DEFAULT 1440 CHECK (session_max_minutes BETWEEN 15 AND 43200),
    ip_allowlist        cidr[] NOT NULL DEFAULT '{}',
    created_at          timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE org_members (
    org_id     uuid NOT NULL REFERENCES organizations ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    role       text NOT NULL CHECK (role IN ('admin', 'member')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, user_id)
);
CREATE INDEX ON org_members (user_id);

-- ------------------------------------------------------ Proyectos y entornos
CREATE TABLE projects (
    id          uuid PRIMARY KEY,
    org_id      uuid NOT NULL REFERENCES organizations ON DELETE CASCADE,
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 128),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 1024),
    created_by  uuid REFERENCES users ON DELETE SET NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (org_id, id)
);

CREATE TABLE environments (
    id                uuid PRIMARY KEY,
    org_id            uuid NOT NULL,
    project_id        uuid NOT NULL,
    name              text NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    slug              text NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$'),
    protected         boolean NOT NULL DEFAULT false,
    key_version       integer NOT NULL DEFAULT 1 CHECK (key_version >= 1),
    rotation_required boolean NOT NULL DEFAULT false,
    position          integer NOT NULL DEFAULT 0,
    created_at        timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE,
    UNIQUE (project_id, slug),
    UNIQUE (org_id, project_id, id)
);

CREATE TABLE project_members (
    org_id     uuid NOT NULL,
    project_id uuid NOT NULL,
    user_id    uuid NOT NULL,
    role       text NOT NULL CHECK (role IN ('admin', 'developer', 'viewer')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, user_id),
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE,
    FOREIGN KEY (org_id, user_id) REFERENCES org_members (org_id, user_id) ON DELETE CASCADE
);
CREATE INDEX ON project_members (org_id, user_id);

CREATE TABLE environment_permissions (
    org_id         uuid NOT NULL,
    project_id     uuid NOT NULL,
    environment_id uuid NOT NULL,
    user_id        uuid NOT NULL,
    can_write      boolean NOT NULL,
    PRIMARY KEY (environment_id, user_id),
    FOREIGN KEY (org_id, project_id, environment_id) REFERENCES environments (org_id, project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, user_id) REFERENCES project_members (project_id, user_id) ON DELETE CASCADE
);

CREATE TABLE environment_key_wraps (
    org_id         uuid NOT NULL,
    project_id     uuid NOT NULL,
    environment_id uuid NOT NULL,
    user_id        uuid NOT NULL,
    key_version    integer NOT NULL,
    ephemeral_key  bytea NOT NULL CHECK (octet_length(ephemeral_key) = 32),
    ciphertext     bytea NOT NULL CHECK (octet_length(ciphertext) = 60),
    wrapped_by     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    signature      bytea NOT NULL CHECK (octet_length(signature) = 64),
    created_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (environment_id, user_id),
    FOREIGN KEY (org_id, project_id, environment_id) REFERENCES environments (org_id, project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, user_id) REFERENCES project_members (project_id, user_id) ON DELETE CASCADE
);

-- ----------------------------------------------------------------- Secretos
-- El servidor no conoce ni siquiera los nombres: clave, valor, etiquetas y
-- comentario viajan dentro del bloque cifrado.
CREATE TABLE secrets (
    id              uuid PRIMARY KEY,
    org_id          uuid NOT NULL,
    project_id      uuid NOT NULL,
    environment_id  uuid NOT NULL,
    current_version integer NOT NULL CHECK (current_version >= 1),
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, project_id, environment_id) REFERENCES environments (org_id, project_id, id) ON DELETE CASCADE,
    UNIQUE (org_id, id)
);
CREATE INDEX ON secrets (environment_id);

CREATE TABLE secret_versions (
    org_id      uuid NOT NULL,
    secret_id   uuid NOT NULL,
    version     integer NOT NULL CHECK (version >= 1),
    key_version integer NOT NULL,
    ciphertext  bytea NOT NULL CHECK (octet_length(ciphertext) BETWEEN 28 AND 262144),
    author_type text NOT NULL CHECK (author_type IN ('user', 'token')),
    author_id   uuid NOT NULL,
    author_name text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (secret_id, version),
    FOREIGN KEY (org_id, secret_id) REFERENCES secrets (org_id, id) ON DELETE CASCADE
);

-- ---------------------------------------------------------- Service Tokens
CREATE TABLE service_tokens (
    id             uuid PRIMARY KEY,
    public_id      text NOT NULL UNIQUE,
    org_id         uuid NOT NULL,
    project_id     uuid NOT NULL,
    environment_id uuid NOT NULL,
    name           text NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    can_write      boolean NOT NULL DEFAULT false,
    auth_hash      bytea NOT NULL CHECK (octet_length(auth_hash) = 32),
    wrapped_key    bytea NOT NULL CHECK (octet_length(wrapped_key) = 60),
    key_version    integer NOT NULL,
    ip_allowlist   cidr[] NOT NULL DEFAULT '{}',
    created_by     uuid REFERENCES users ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    expires_at     timestamptz NOT NULL,
    last_used_at   timestamptz,
    revoked_at     timestamptz,
    FOREIGN KEY (org_id, project_id, environment_id) REFERENCES environments (org_id, project_id, id) ON DELETE CASCADE
);
CREATE INDEX ON service_tokens (project_id);

-- ------------------------------------------------------------- Invitaciones
CREATE TABLE invitations (
    id           uuid PRIMARY KEY,
    org_id       uuid NOT NULL REFERENCES organizations ON DELETE CASCADE,
    token_hash   text NOT NULL UNIQUE,
    username     text NOT NULL CHECK (username = lower(username)),
    org_role     text NOT NULL CHECK (org_role IN ('admin', 'member')),
    project_id   uuid,
    project_role text CHECK (project_role IN ('admin', 'developer', 'viewer')),
    env_access   jsonb NOT NULL DEFAULT '[]',
    invited_by   uuid REFERENCES users ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    accepted_at  timestamptz,
    revoked_at   timestamptz,
    FOREIGN KEY (org_id, project_id) REFERENCES projects (org_id, id) ON DELETE CASCADE,
    CHECK ((project_id IS NULL) = (project_role IS NULL))
);
CREATE INDEX ON invitations (org_id);

-- ------------------------------------- Recuperación por quórum (Shamir t de n)
CREATE TABLE org_recovery (
    org_id     uuid PRIMARY KEY REFERENCES organizations ON DELETE CASCADE,
    id         uuid NOT NULL UNIQUE,
    public_key bytea NOT NULL CHECK (octet_length(public_key) = 32),
    threshold  integer NOT NULL CHECK (threshold BETWEEN 2 AND 10),
    shares     integer NOT NULL CHECK (shares BETWEEN threshold AND 10),
    created_by uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    signature  bytea NOT NULL CHECK (octet_length(signature) = 64),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE org_recovery_shares (
    org_id        uuid NOT NULL,
    recovery_id   uuid NOT NULL REFERENCES org_recovery (id) ON DELETE CASCADE,
    custodian_id  uuid NOT NULL,
    ephemeral_key bytea NOT NULL CHECK (octet_length(ephemeral_key) = 32),
    ciphertext    bytea NOT NULL,
    PRIMARY KEY (recovery_id, custodian_id),
    FOREIGN KEY (org_id, custodian_id) REFERENCES org_members (org_id, user_id) ON DELETE CASCADE
);

CREATE TABLE org_recovery_wraps (
    org_id         uuid NOT NULL,
    recovery_id    uuid NOT NULL REFERENCES org_recovery (id) ON DELETE CASCADE,
    project_id     uuid NOT NULL,
    environment_id uuid NOT NULL,
    key_version    integer NOT NULL,
    ephemeral_key  bytea NOT NULL CHECK (octet_length(ephemeral_key) = 32),
    ciphertext     bytea NOT NULL CHECK (octet_length(ciphertext) = 60),
    PRIMARY KEY (recovery_id, environment_id),
    FOREIGN KEY (org_id, project_id, environment_id) REFERENCES environments (org_id, project_id, id) ON DELETE CASCADE
);

CREATE TABLE org_recovery_requests (
    id           uuid PRIMARY KEY,
    org_id       uuid NOT NULL,
    recovery_id  uuid NOT NULL REFERENCES org_recovery (id) ON DELETE CASCADE,
    requested_by uuid NOT NULL,
    reason       text NOT NULL CHECK (length(reason) BETWEEN 1 AND 512),
    created_at   timestamptz NOT NULL DEFAULT now(),
    closed_at    timestamptz,
    FOREIGN KEY (org_id, requested_by) REFERENCES org_members (org_id, user_id) ON DELETE CASCADE
);

CREATE TABLE org_recovery_approvals (
    org_id        uuid NOT NULL,
    request_id    uuid NOT NULL REFERENCES org_recovery_requests ON DELETE CASCADE,
    custodian_id  uuid NOT NULL,
    ephemeral_key bytea NOT NULL CHECK (octet_length(ephemeral_key) = 32),
    ciphertext    bytea NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (request_id, custodian_id),
    FOREIGN KEY (org_id, custodian_id) REFERENCES org_members (org_id, user_id) ON DELETE CASCADE
);

-- ---------------------------------------------------------------- Auditoría
CREATE TABLE audit_logs (
    id             uuid PRIMARY KEY,
    org_id         uuid NOT NULL,
    seq            bigint NOT NULL,
    created_at     timestamptz NOT NULL,
    actor_type     text NOT NULL CHECK (actor_type IN ('user', 'token', 'system')),
    actor_id       uuid,
    actor_name     text NOT NULL,
    action         text NOT NULL,
    resource_type  text NOT NULL,
    resource_id    text NOT NULL,
    project_id     uuid,
    environment_id uuid,
    ip             text NOT NULL,
    source         text NOT NULL CHECK (source IN ('web', 'cli', 'token', 'system')),
    user_agent     text NOT NULL,
    metadata       json NOT NULL,
    prev_hash      bytea NOT NULL,
    hash           bytea NOT NULL,
    UNIQUE (org_id, seq)
);
CREATE INDEX ON audit_logs (org_id, project_id, seq DESC);
COMMENT ON COLUMN audit_logs.metadata IS 'json y no jsonb: el hash cubre los bytes exactos';

CREATE TABLE audit_heads (
    org_id uuid PRIMARY KEY,
    seq    bigint NOT NULL,
    hash   bytea NOT NULL
);

-- ------------------------------------------------------- Row-Level Security
ALTER TABLE organizations           ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_members             ENABLE ROW LEVEL SECURITY;
ALTER TABLE projects                ENABLE ROW LEVEL SECURITY;
ALTER TABLE environments            ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_members         ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_permissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE environment_key_wraps   ENABLE ROW LEVEL SECURITY;
ALTER TABLE secrets                 ENABLE ROW LEVEL SECURITY;
ALTER TABLE secret_versions         ENABLE ROW LEVEL SECURITY;
ALTER TABLE service_tokens          ENABLE ROW LEVEL SECURITY;
ALTER TABLE invitations             ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_recovery            ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_recovery_shares     ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_recovery_wraps      ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_recovery_requests   ENABLE ROW LEVEL SECURITY;
ALTER TABLE org_recovery_approvals  ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_logs              ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_heads             ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant ON organizations           USING (id = app_org()) WITH CHECK (id = app_org());
CREATE POLICY tenant ON org_members             USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON projects                USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON environments            USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON project_members         USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON environment_permissions USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON environment_key_wraps   USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON secrets                 USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON secret_versions         USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON service_tokens          USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON invitations             USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON org_recovery            USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON org_recovery_shares     USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON org_recovery_wraps      USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON org_recovery_requests   USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON org_recovery_approvals  USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON audit_logs              USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON audit_heads             USING (org_id = app_org()) WITH CHECK (org_id = app_org());

-- Lecturas previas a elegir organización: solo SELECT y solo lo propio.
CREATE POLICY own_membership ON org_members   FOR SELECT USING (user_id = app_user());
CREATE POLICY own_orgs       ON organizations FOR SELECT USING (
    EXISTS (SELECT 1 FROM org_members m WHERE m.org_id = organizations.id AND m.user_id = app_user()));
CREATE POLICY by_token_hash  ON invitations    FOR SELECT USING (token_hash = app_lookup());
CREATE POLICY by_public_id   ON service_tokens FOR SELECT USING (public_id = app_lookup());

-- ------------------------------------------- Privilegios mínimos del servidor
GRANT USAGE ON SCHEMA public TO zek_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON
    users, totp_backup_codes, webauthn_credentials, identity_pins, organizations, org_members,
    projects, environments, project_members, environment_permissions, environment_key_wraps,
    secrets, secret_versions, service_tokens, invitations,
    org_recovery, org_recovery_shares, org_recovery_wraps, org_recovery_requests, org_recovery_approvals
    TO zek_app;
GRANT SELECT, INSERT ON audit_logs TO zek_app;
GRANT SELECT, INSERT, UPDATE ON audit_heads TO zek_app;

-- +goose Down
DROP TABLE audit_heads, audit_logs, org_recovery_approvals, org_recovery_requests, org_recovery_wraps,
    org_recovery_shares, org_recovery, invitations, service_tokens, secret_versions, secrets,
    environment_key_wraps, environment_permissions, project_members, environments, projects,
    org_members, organizations, identity_pins, webauthn_credentials, totp_backup_codes, users;
DROP FUNCTION app_org(), app_user(), app_lookup();
