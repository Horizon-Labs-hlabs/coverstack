-- Coverstack schema. Everything a user enters is stored encrypted (column
-- "sealed"): names, amounts, contacts, dates and documents. In the clear are
-- only identifiers, timestamps and what sign-in needs.

CREATE TABLE users (
    id                uuid PRIMARY KEY DEFAULT uuidv7(),
    username          text NOT NULL,
    role              text NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
    disabled          boolean NOT NULL DEFAULT false,
    -- password: argon2id parameters, salt and verifier (never the key itself)
    pw_salt           bytea NOT NULL,
    pw_memory         integer NOT NULL,
    pw_time           integer NOT NULL,
    pw_threads        smallint NOT NULL,
    pw_verifier       bytea NOT NULL,
    -- the user's data key, wrapped by password and by recovery key
    dek_password      bytea NOT NULL,
    dek_recovery      bytea NOT NULL,
    totp_secret       bytea,
    totp_enabled      boolean NOT NULL DEFAULT false,
    totp_last_counter bigint NOT NULL DEFAULT 0,
    failed_codes      integer NOT NULL DEFAULT 0,
    locked_until      timestamptz,
    last_login_at     timestamptz,
    created_at        timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_username_idx ON users (lower(username));

CREATE TABLE sessions (
    id_hash      bytea PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mfa_pending  boolean NOT NULL DEFAULT false,
    dek          bytea NOT NULL, -- wrapped by a key derived from the session token
    ip           text NOT NULL DEFAULT '',
    user_agent   text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions (user_id);

-- One-time links with which new users create their own account. Admins never
-- know or set a password.
CREATE TABLE invites (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    token_hash bytea NOT NULL UNIQUE,
    role       text NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
    created_by uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

CREATE TABLE records (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('contract', 'plan', 'account')),
    sealed     bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX records_user_idx ON records (user_id, kind);

CREATE TABLE documents (
    id         uuid PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    record_id  uuid NOT NULL REFERENCES records(id) ON DELETE CASCADE,
    meta       bytea NOT NULL, -- file name and type, encrypted
    content    bytea NOT NULL,
    size       integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX documents_record_idx ON documents (record_id);
CREATE INDEX documents_user_idx ON documents (user_id);
ALTER TABLE documents ALTER COLUMN content SET STORAGE EXTERNAL; -- ciphertext does not compress

-- Security events only (sign-ins, password changes …), never financial data.
CREATE TABLE audit_log (
    id       bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    at       timestamptz NOT NULL DEFAULT now(),
    user_id  uuid,
    username text NOT NULL DEFAULT '',
    ip       text NOT NULL DEFAULT '',
    action   text NOT NULL,
    detail   text NOT NULL DEFAULT ''
);
CREATE INDEX audit_user_idx ON audit_log (user_id, id DESC);

-- Append-only, even for the application role. Rows may only be deleted once
-- they are older than 90 days (retention, data minimisation).
CREATE FUNCTION audit_log_immutable() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND OLD.at < now() - interval '90 days' THEN RETURN OLD; END IF;
    RAISE EXCEPTION 'audit_log is append-only';
END $$;
CREATE TRIGGER audit_log_guard BEFORE UPDATE OR DELETE ON audit_log
    FOR EACH ROW EXECUTE FUNCTION audit_log_immutable();
