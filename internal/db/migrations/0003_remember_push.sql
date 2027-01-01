-- "Stay signed in on this device": such a session has no idle limit and lives
-- for CS_SESSION_REMEMBER.
ALTER TABLE sessions ADD COLUMN remember boolean NOT NULL DEFAULT false;

-- Browsers that receive notifications. The address is a secret of its own and
-- sealed with the server key: reminders go out while nobody is signed in.
CREATE TABLE push_devices (
    id         bytea PRIMARY KEY, -- hash of the address
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    sealed     bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_devices_user_idx ON push_devices (user_id);

-- The monthly reminder to enter account balances.
CREATE TABLE reminders (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    day     smallint NOT NULL CHECK (day BETWEEN 1 AND 31), -- shorter months: their last day
    tz      text NOT NULL,
    next_at timestamptz NOT NULL
);
CREATE INDEX reminders_next_idx ON reminders (next_at);
