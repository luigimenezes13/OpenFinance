CREATE TABLE portfolio_fee_assessments (
    id                    uuid        NOT NULL PRIMARY KEY,
    investor_id           uuid        NOT NULL,
    semester              text        NOT NULL,
    benchmark             text        NOT NULL,
    benchmark_share       text        NOT NULL,
    fee_rate              text        NOT NULL,
    mark_index            text        NOT NULL,
    mark_day              date        NOT NULL,
    valued_on             date        NOT NULL,
    portfolio_value       bigint      NOT NULL,
    portfolio_index       text        NOT NULL,
    benchmark_factor      text        NOT NULL,
    excess_amount         bigint      NOT NULL,
    calculated_amount     bigint      NOT NULL,
    due_amount            bigint      NOT NULL,
    charging              text        NOT NULL,
    mark_after_index      text        NOT NULL,
    mark_after_day        date        NOT NULL,
    currency              text        NOT NULL,
    assessed_at           timestamptz NOT NULL,
    CONSTRAINT portfolio_fee_assessments_investor_id_semester UNIQUE (investor_id, semester),
    CONSTRAINT portfolio_fee_assessments_semester CHECK (semester ~ '^[0-9]{4}-H[12]$'),
    CONSTRAINT portfolio_fee_assessments_benchmark_not_blank CHECK (btrim(benchmark) <> ''),
    CONSTRAINT portfolio_fee_assessments_exact_ratios CHECK (
        benchmark_share ~ '^-?[0-9]+(/[0-9]+)?$' AND fee_rate ~ '^-?[0-9]+(/[0-9]+)?$'
        AND mark_index ~ '^-?[0-9]+(/[0-9]+)?$' AND portfolio_index ~ '^-?[0-9]+(/[0-9]+)?$'
        AND benchmark_factor ~ '^-?[0-9]+(/[0-9]+)?$' AND mark_after_index ~ '^-?[0-9]+(/[0-9]+)?$'
    ),
    CONSTRAINT portfolio_fee_assessments_amounts_not_negative CHECK (
        portfolio_value >= 0 AND excess_amount >= 0 AND calculated_amount >= 0 AND due_amount >= 0
    ),
    CONSTRAINT portfolio_fee_assessments_charging_disabled CHECK (charging = 'disabled'),
    CONSTRAINT portfolio_fee_assessments_nothing_due_while_disabled CHECK (charging <> 'disabled' OR due_amount = 0),
    CONSTRAINT portfolio_fee_assessments_currency CHECK (currency IN ('BRL', 'USD'))
);
