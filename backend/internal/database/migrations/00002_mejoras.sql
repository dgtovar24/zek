-- +goose Up

-- ------------------------------------------------------------------- Papelera
-- Un secreto borrado conserva su historial cifrado 30 días. Las rotaciones lo
-- vuelven a cifrar como a los demás.
ALTER TABLE secrets
    ADD COLUMN deleted_at      timestamptz,
    ADD COLUMN deleted_by_name text,
    ADD CHECK ((deleted_at IS NULL) = (deleted_by_name IS NULL));
CREATE INDEX secrets_trash ON secrets (deleted_at) WHERE deleted_at IS NOT NULL;

-- La limpieza periódica no sabe aún a qué organización mirar. Solo devuelve
-- identificadores: el borrado se hace dentro de cada una, con RLS.
-- +goose StatementBegin
CREATE FUNCTION expired_trash(before timestamptz) RETURNS SETOF uuid LANGUAGE sql STABLE SECURITY DEFINER SET search_path = pg_catalog, public AS
$$ SELECT DISTINCT org_id FROM public.secrets WHERE deleted_at < before $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION expired_trash(timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION expired_trash(timestamptz) TO zek_app;

-- ---------------------------------- Service Tokens que sobreviven a la rotación
ALTER TABLE service_tokens
    ADD COLUMN enc_public_key bytea CHECK (octet_length(enc_public_key) = 32),
    ADD COLUMN key_signature  bytea CHECK (octet_length(key_signature) = 64),
    ADD CHECK ((enc_public_key IS NULL) = (key_signature IS NULL)),
    ADD UNIQUE (org_id, id);
COMMENT ON COLUMN service_tokens.key_version IS 'Versión de la clave que abre wrapped_key: la de cuando se creó el token';
COMMENT ON COLUMN service_tokens.enc_public_key IS 'Clave X25519 del token, firmada por quien lo creó. Sin ella, rotar lo anula';

-- Un enlace por rotación: lleva de la clave anterior a la nueva y solo lo abre
-- quien tiene el token y, además, la clave anterior.
CREATE TABLE service_token_links (
    org_id        uuid NOT NULL,
    token_id      uuid NOT NULL,
    key_version   integer NOT NULL CHECK (key_version >= 2),
    ephemeral_key bytea NOT NULL CHECK (octet_length(ephemeral_key) = 32),
    ciphertext    bytea NOT NULL CHECK (octet_length(ciphertext) = 60),
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (token_id, key_version),
    FOREIGN KEY (org_id, token_id) REFERENCES service_tokens (org_id, id) ON DELETE CASCADE
);

-- ---------------------------------------------------------- Valores personales
-- Un solo bloque por persona y entorno, cifrado y firmado para sí misma: el
-- servidor no sabe cuántos valores tiene ni cómo se llaman.
CREATE TABLE personal_values (
    org_id         uuid NOT NULL,
    project_id     uuid NOT NULL,
    environment_id uuid NOT NULL,
    user_id        uuid NOT NULL,
    version        integer NOT NULL CHECK (version >= 1),
    ephemeral_key  bytea NOT NULL CHECK (octet_length(ephemeral_key) = 32),
    ciphertext     bytea NOT NULL CHECK (octet_length(ciphertext) BETWEEN 28 AND 262144),
    signature      bytea NOT NULL CHECK (octet_length(signature) = 64),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (environment_id, user_id),
    FOREIGN KEY (org_id, project_id, environment_id) REFERENCES environments (org_id, project_id, id) ON DELETE CASCADE,
    FOREIGN KEY (project_id, user_id) REFERENCES project_members (project_id, user_id) ON DELETE CASCADE
);

-- ------------------------------------------------------- Aprobación de cambios
ALTER TABLE environments ADD COLUMN require_approval boolean NOT NULL DEFAULT false;

-- La propuesta guarda el lote ya cifrado. Al cerrarse se borra: lo aceptado
-- queda en secret_versions y lo demás no debe sobrevivir.
CREATE TABLE change_requests (
    id              uuid PRIMARY KEY,
    org_id          uuid NOT NULL,
    project_id      uuid NOT NULL,
    environment_id  uuid NOT NULL,
    key_version     integer NOT NULL,
    note            bytea CHECK (octet_length(note) BETWEEN 28 AND 4096),
    batch           bytea NOT NULL,
    proposed_by     uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    proposed_name   text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (org_id, project_id, environment_id) REFERENCES environments (org_id, project_id, id) ON DELETE CASCADE
);
CREATE INDEX ON change_requests (environment_id, created_at);
COMMENT ON COLUMN change_requests.note IS 'Motivo, cifrado con la clave del entorno';

ALTER TABLE service_token_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE personal_values     ENABLE ROW LEVEL SECURITY;
ALTER TABLE change_requests     ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON service_token_links USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON personal_values     USING (org_id = app_org()) WITH CHECK (org_id = app_org());
CREATE POLICY tenant ON change_requests     USING (org_id = app_org()) WITH CHECK (org_id = app_org());
GRANT SELECT, INSERT, UPDATE, DELETE ON service_token_links, personal_values, change_requests TO zek_app;

-- +goose Down
DROP TABLE change_requests, personal_values, service_token_links;
ALTER TABLE environments DROP COLUMN require_approval;
ALTER TABLE service_tokens DROP COLUMN enc_public_key, DROP COLUMN key_signature;
ALTER TABLE service_tokens DROP CONSTRAINT service_tokens_org_id_id_key;
DROP FUNCTION expired_trash(timestamptz);
DELETE FROM secrets WHERE deleted_at IS NOT NULL;
ALTER TABLE secrets DROP COLUMN deleted_at, DROP COLUMN deleted_by_name;
