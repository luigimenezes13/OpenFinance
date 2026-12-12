CREATE TABLE benchmark_rates (
    benchmark  text    NOT NULL,
    day        date    NOT NULL,
    daily_rate numeric NOT NULL,
    PRIMARY KEY (benchmark, day),
    CONSTRAINT benchmark_rates_benchmark_not_blank CHECK (btrim(benchmark) <> '')
);
