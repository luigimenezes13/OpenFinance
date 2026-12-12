CREATE TABLE portfolio_connections (
    id                   uuid        NOT NULL PRIMARY KEY,
    investor_id          uuid        NOT NULL,
    provider             text        NOT NULL,
    item_reference       text        NOT NULL,
    institution_name     text        NOT NULL,
    connected_at         timestamptz NOT NULL,
    last_synchronized_at timestamptz,
    CONSTRAINT portfolio_connections_provider_not_blank CHECK (btrim(provider) <> ''),
    CONSTRAINT portfolio_connections_item_reference_not_blank CHECK (btrim(item_reference) <> ''),
    CONSTRAINT portfolio_connections_institution_name_not_blank CHECK (btrim(institution_name) <> ''),
    CONSTRAINT portfolio_connections_provider_item_reference UNIQUE (provider, item_reference)
);
CREATE INDEX portfolio_connections_investor_id ON portfolio_connections (investor_id);

CREATE TABLE portfolio_holdings (
    id            uuid NOT NULL PRIMARY KEY,
    connection_id uuid NOT NULL REFERENCES portfolio_connections (id),
    investor_id   uuid NOT NULL,
    reference     text NOT NULL,
    name          text NOT NULL,
    kind          text NOT NULL,
    currency      text NOT NULL,
    status        text NOT NULL,
    CONSTRAINT portfolio_holdings_reference_not_blank CHECK (btrim(reference) <> ''),
    CONSTRAINT portfolio_holdings_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT portfolio_holdings_kind CHECK (
        kind IN ('fixed_income', 'mutual_fund', 'equity', 'etf', 'pension', 'structured_note', 'other')
    ),
    CONSTRAINT portfolio_holdings_currency CHECK (currency IN ('BRL', 'USD')),
    CONSTRAINT portfolio_holdings_status CHECK (status IN ('active', 'withdrawn')),
    CONSTRAINT portfolio_holdings_connection_id_reference UNIQUE (connection_id, reference)
);
CREATE INDEX portfolio_holdings_investor_id ON portfolio_holdings (investor_id);

CREATE TABLE portfolio_position_snapshots (
    holding_id   uuid   NOT NULL REFERENCES portfolio_holdings (id),
    as_of        date   NOT NULL,
    gross_amount bigint NOT NULL,
    net_amount   bigint NOT NULL,
    taxes_amount bigint NOT NULL,
    PRIMARY KEY (holding_id, as_of),
    CONSTRAINT portfolio_position_snapshots_not_negative CHECK (
        gross_amount >= 0 AND net_amount >= 0 AND taxes_amount >= 0
    )
);

CREATE TABLE portfolio_movements (
    id          uuid        NOT NULL PRIMARY KEY,
    holding_id  uuid        NOT NULL REFERENCES portfolio_holdings (id),
    reference   text        NOT NULL,
    kind        text        NOT NULL,
    amount      bigint      NOT NULL,
    occurred_at timestamptz NOT NULL,
    CONSTRAINT portfolio_movements_reference_not_blank CHECK (btrim(reference) <> ''),
    CONSTRAINT portfolio_movements_kind CHECK (
        kind IN ('contribution', 'withdrawal', 'income', 'tax', 'transfer_in', 'transfer_out')
    ),
    CONSTRAINT portfolio_movements_amount_positive CHECK (amount > 0),
    CONSTRAINT portfolio_movements_holding_id_reference UNIQUE (holding_id, reference)
);
CREATE INDEX portfolio_movements_occurred_at ON portfolio_movements (holding_id, occurred_at);
