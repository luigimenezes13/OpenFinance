-- The tables that deprecated/ created, with the same names. On a database that
-- already has them this file changes nothing. Later files go without IF NOT EXISTS.

CREATE TABLE IF NOT EXISTS users (
    id                uuid        NOT NULL PRIMARY KEY,
    email             varchar     NOT NULL,
    name              varchar     NOT NULL,
    external_provider varchar     NOT NULL,
    external_subject  varchar     NOT NULL,
    registered_at     timestamptz NOT NULL,
    created_at        timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL,
    avatar_url        varchar     NOT NULL DEFAULT '',
    CONSTRAINT users_email_not_blank CHECK (btrim(email) <> ''),
    CONSTRAINT users_external_identity_complete CHECK (btrim(external_provider) <> '' AND btrim(external_subject) <> ''),
    CONSTRAINT users_name_not_blank CHECK (btrim(name) <> '')
);
CREATE INDEX IF NOT EXISTS user_email ON users (email);
CREATE UNIQUE INDEX IF NOT EXISTS user_external_provider_external_subject ON users (external_provider, external_subject);

CREATE TABLE IF NOT EXISTS accounts (
    id                         uuid        NOT NULL PRIMARY KEY,
    user_id                    uuid        NOT NULL,
    name                       varchar     NOT NULL,
    kind                       varchar     NOT NULL,
    balance_amount             bigint      NOT NULL,
    balance_currency           varchar     NOT NULL,
    balance_as_of              timestamptz NOT NULL,
    source_provider            varchar     NOT NULL DEFAULT '',
    source_provider_account_id varchar     NOT NULL DEFAULT '',
    created_at                 timestamptz NOT NULL,
    updated_at                 timestamptz NOT NULL,
    CONSTRAINT accounts_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT accounts_source_pair CHECK (
        (source_provider = '' AND source_provider_account_id = '')
        OR (source_provider <> '' AND source_provider_account_id <> '')
    )
);
CREATE UNIQUE INDEX IF NOT EXISTS account_source_provider_source_provider_account_id
    ON accounts (source_provider, source_provider_account_id) WHERE source_provider <> '';
CREATE INDEX IF NOT EXISTS account_user_id ON accounts (user_id);

CREATE TABLE IF NOT EXISTS categories (
    id         uuid        NOT NULL PRIMARY KEY,
    user_id    uuid        NOT NULL,
    name       varchar     NOT NULL,
    parent_id  uuid,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT categories_name_not_blank CHECK (btrim(name) <> ''),
    CONSTRAINT categories_parent_not_self CHECK (parent_id IS NULL OR parent_id <> id)
);
CREATE INDEX IF NOT EXISTS category_parent_id ON categories (parent_id);
CREATE INDEX IF NOT EXISTS category_user_id ON categories (user_id);

CREATE TABLE IF NOT EXISTS category_rules (
    id          uuid        NOT NULL PRIMARY KEY,
    keyword     varchar     NOT NULL,
    created_at  timestamptz NOT NULL,
    category_id uuid        NOT NULL,
    CONSTRAINT category_rules_categories_rules FOREIGN KEY (category_id) REFERENCES categories (id) ON DELETE CASCADE,
    CONSTRAINT category_rules_keyword_not_blank CHECK (btrim(keyword) <> '')
);
CREATE UNIQUE INDEX IF NOT EXISTS categoryrule_category_id_keyword ON category_rules (category_id, keyword);

CREATE TABLE IF NOT EXISTS transactions (
    id                                   uuid        NOT NULL PRIMARY KEY,
    user_id                              uuid        NOT NULL,
    account_id                           uuid        NOT NULL,
    amount                               bigint      NOT NULL,
    currency                             varchar     NOT NULL,
    occurred_at                          timestamptz NOT NULL,
    description                          varchar     NOT NULL,
    reconciled                           boolean     NOT NULL DEFAULT false,
    category_id                          uuid,
    category_assigned_by                 varchar     NOT NULL DEFAULT '',
    category_assigned_at                 timestamptz,
    external_ref_provider                varchar     NOT NULL DEFAULT '',
    external_ref_provider_transaction_id varchar     NOT NULL DEFAULT '',
    created_at                           timestamptz NOT NULL,
    updated_at                           timestamptz NOT NULL,
    CONSTRAINT transactions_amount_not_zero CHECK (amount <> 0),
    CONSTRAINT transactions_category_assignment_complete CHECK (
        (category_id IS NULL AND category_assigned_by = '' AND category_assigned_at IS NULL)
        OR (category_id IS NOT NULL AND category_assigned_by <> '' AND category_assigned_at IS NOT NULL)
    ),
    CONSTRAINT transactions_description_not_blank CHECK (btrim(description) <> ''),
    CONSTRAINT transactions_external_ref_pair CHECK (
        (external_ref_provider = '' AND external_ref_provider_transaction_id = '')
        OR (external_ref_provider <> '' AND external_ref_provider_transaction_id <> '')
    ),
    CONSTRAINT transactions_reconciled_requires_ref CHECK (reconciled = false OR external_ref_provider <> '')
);
CREATE INDEX IF NOT EXISTS transaction_account_id ON transactions (account_id);
CREATE INDEX IF NOT EXISTS transaction_category_id ON transactions (category_id);
CREATE INDEX IF NOT EXISTS transaction_user_id_occurred_at ON transactions (user_id, occurred_at);
