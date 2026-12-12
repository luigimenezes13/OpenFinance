CREATE TABLE outbox_events (
    id          uuid        NOT NULL PRIMARY KEY,
    name        text        NOT NULL,
    version     integer     NOT NULL,
    occurred_at timestamptz NOT NULL,
    payload     jsonb       NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT outbox_events_version CHECK (version >= 1)
);
