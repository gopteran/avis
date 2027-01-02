-- Key/value facts about the database itself (for example the owner's approval).
CREATE TABLE meta (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

-- Discord objects avis manages, by ID. The name is only for display.
CREATE TABLE managed_objects (
    guild_id   INTEGER NOT NULL,
    kind       TEXT    NOT NULL CHECK (kind IN ('role', 'channel', 'message')),
    discord_id INTEGER NOT NULL,
    name       TEXT    NOT NULL DEFAULT '',
    source     TEXT    NOT NULL DEFAULT 'command' CHECK (source IN ('command', 'git')),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (guild_id, kind, discord_id)
) STRICT;

-- Who may hold a protected role.
CREATE TABLE protected_role_members (
    guild_id INTEGER NOT NULL,
    role_id  INTEGER NOT NULL,
    user_id  INTEGER NOT NULL,
    PRIMARY KEY (guild_id, role_id, user_id)
) STRICT;

CREATE TABLE guild_settings (
    guild_id INTEGER NOT NULL,
    key      TEXT    NOT NULL,
    value    TEXT    NOT NULL,
    PRIMARY KEY (guild_id, key)
) STRICT;

-- Who changed which role, channel or permission. Times are unix seconds (UTC).
CREATE TABLE audit_log (
    id          INTEGER PRIMARY KEY,
    guild_id    INTEGER NOT NULL,
    at          INTEGER NOT NULL,
    actor_id    INTEGER NOT NULL DEFAULT 0,
    action      TEXT    NOT NULL,
    target_kind TEXT    NOT NULL DEFAULT '',
    target_id   INTEGER NOT NULL DEFAULT 0,
    detail      TEXT    NOT NULL DEFAULT '',
    reason      TEXT    NOT NULL DEFAULT '',
    discord_entry_id INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX audit_log_guild_at ON audit_log (guild_id, at);
-- A Discord audit log entry is stored once, also after a gateway replay.
CREATE UNIQUE INDEX audit_log_entry ON audit_log (guild_id, discord_entry_id) WHERE discord_entry_id != 0;
