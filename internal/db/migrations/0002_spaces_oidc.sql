-- Spaces: every area of a user (insurance, costs …) and every shared household
-- has its own key. The key is stored once per member, encrypted to that
-- member's public key – that is how areas are shared without the server being
-- able to read them.

ALTER TABLE users
    ADD COLUMN public_key   bytea, -- sealed with the server key: a swapped key is noticed
    ADD COLUMN private_key  bytea, -- wrapped by the user's data key
    ADD COLUMN oidc_issuer  text,
    ADD COLUMN oidc_subject text,
    ADD CONSTRAINT users_oidc_both CHECK ((oidc_issuer IS NULL) = (oidc_subject IS NULL));
CREATE UNIQUE INDEX users_oidc_idx ON users (oidc_issuer, oidc_subject);

-- signed in through the identity provider, which stands for the second factor
ALTER TABLE sessions ADD COLUMN oidc boolean NOT NULL DEFAULT false;

CREATE TABLE spaces (
    id         uuid PRIMARY KEY,
    owner_id   uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    area       text NOT NULL CHECK (area IN ('insurance', 'costs', 'income', 'investments', 'plans', 'shared')),
    meta       bytea, -- name and split of a shared space, encrypted
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX spaces_area_idx ON spaces (owner_id, area) WHERE area <> 'shared';

-- Owner and everybody the space is shared with. In a shared space every member
-- may write, in a personal area only the owner.
CREATE TABLE space_members (
    space_id   uuid NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    sealed_key bytea NOT NULL,
    accepted   boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (space_id, user_id)
);
CREATE INDEX space_members_user_idx ON space_members (user_id);

-- A row belongs to a space. Rows from before this migration still belong to a
-- user and are encrypted with the user's data key; only the owner can move
-- them, which happens at the next sign-in.
ALTER TABLE records
    ADD COLUMN space_id uuid REFERENCES spaces(id) ON DELETE CASCADE,
    ALTER COLUMN user_id DROP NOT NULL,
    ADD CONSTRAINT records_one_owner CHECK ((space_id IS NULL) <> (user_id IS NULL)),
    DROP CONSTRAINT records_kind_check,
    ADD CONSTRAINT records_kind_check CHECK (kind IN ('contract', 'plan', 'account', 'budget', 'spending'));
CREATE INDEX records_space_idx ON records (space_id, kind);

-- Documents follow their contract.
ALTER TABLE documents ALTER COLUMN user_id DROP NOT NULL;

-- When somebody leaves the instance, a shared space passes to the member who
-- has been in it the longest. Without another member it goes with its owner.
CREATE FUNCTION pass_on_shared_spaces() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE spaces s SET owner_id = heir.user_id
    FROM (SELECT DISTINCT ON (m.space_id) m.space_id, m.user_id FROM space_members m
          WHERE m.accepted AND m.user_id <> OLD.id ORDER BY m.space_id, m.created_at, m.user_id) heir
    WHERE s.id = heir.space_id AND s.owner_id = OLD.id AND s.area = 'shared';
    RETURN OLD;
END $$;
CREATE TRIGGER users_pass_on_shared BEFORE DELETE ON users
    FOR EACH ROW EXECUTE FUNCTION pass_on_shared_spaces();
