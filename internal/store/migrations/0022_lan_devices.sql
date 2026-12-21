-- Manual registrations have their own IDs, independent of Tailscale nodes.
CREATE TABLE lan_devices (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    address     TEXT NOT NULL UNIQUE,
    kind        TEXT NOT NULL DEFAULT 'other',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
) STRICT;
