CREATE TABLE agent_suggestions (
    id                 uuid        NOT NULL PRIMARY KEY,
    recipient_id       uuid        NOT NULL,
    agent              text        NOT NULL,
    nature             text        NOT NULL,
    action             text        NOT NULL,
    rationale          text        NOT NULL,
    checked_points     jsonb       NOT NULL,
    origin_event_id    uuid        NOT NULL,
    origin_event_name  text        NOT NULL,
    origin_occurred_at timestamptz NOT NULL,
    status             text        NOT NULL,
    suggested_at       timestamptz NOT NULL,
    expires_at         timestamptz NOT NULL,
    answered_by        uuid,
    answered_at        timestamptz,
    CONSTRAINT agent_suggestions_status CHECK (status IN ('suggested', 'accepted', 'declined', 'expired')),
    CONSTRAINT agent_suggestions_nature CHECK (nature IN ('organization', 'investment_advice')),
    CONSTRAINT agent_suggestions_agent_not_blank CHECK (btrim(agent) <> ''),
    CONSTRAINT agent_suggestions_rationale_not_blank CHECK (btrim(rationale) <> ''),
    CONSTRAINT agent_suggestions_validity CHECK (expires_at > suggested_at),
    CONSTRAINT agent_suggestions_answer CHECK (
        (status IN ('accepted', 'declined')) = (answered_by IS NOT NULL AND answered_at IS NOT NULL)
        AND (answered_by IS NULL) = (answered_at IS NULL)
    )
);
CREATE UNIQUE INDEX agent_suggestions_origin ON agent_suggestions (agent, origin_event_id);
CREATE UNIQUE INDEX agent_suggestions_open ON agent_suggestions (agent, recipient_id, action) WHERE status = 'suggested';
CREATE INDEX agent_suggestions_recipient ON agent_suggestions (recipient_id, suggested_at DESC);
CREATE INDEX agent_suggestions_lapsing ON agent_suggestions (expires_at) WHERE status = 'suggested';
