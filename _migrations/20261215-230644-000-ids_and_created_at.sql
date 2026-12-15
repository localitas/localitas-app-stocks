-- Every record has its own internal ID and the moment it was made. The
-- caches stay keyed as they were and gain a ULID beside the key; a cached
-- row was made when it was cached (updated_at), a chart point, which keeps
-- no such time, at the migration. SQLite cannot add a column with a
-- non-constant default, so each table is rebuilt
-- (https://sqlite.org/lang_altertable.html#otheralter) with its indexes.

CREATE TABLE IF NOT EXISTS chart_cache_new (
    id TEXT NOT NULL UNIQUE DEFAULT (gen_ulid()),
    symbol TEXT NOT NULL,
    interval TEXT NOT NULL,
    timestamp INTEGER NOT NULL,
    open REAL NOT NULL DEFAULT 0,
    high REAL NOT NULL DEFAULT 0,
    low REAL NOT NULL DEFAULT 0,
    close REAL NOT NULL DEFAULT 0,
    volume INTEGER NOT NULL DEFAULT 0,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (symbol, interval, timestamp)
);

INSERT INTO chart_cache_new (id, symbol, interval, timestamp, open, high, low, close, volume, created_at)
SELECT gen_ulid(), symbol, interval, timestamp, open, high, low, close, volume, unixepoch()
FROM chart_cache;

DROP TABLE chart_cache;

ALTER TABLE chart_cache_new RENAME TO chart_cache;

CREATE INDEX IF NOT EXISTS idx_chart_cache_symbol ON chart_cache(symbol, interval);

CREATE TABLE IF NOT EXISTS etf_holdings_cache_new (
    id TEXT NOT NULL UNIQUE DEFAULT (gen_ulid()),
    etf_symbol TEXT NOT NULL,
    symbol TEXT NOT NULL,
    name TEXT NOT NULL DEFAULT '',
    weight REAL NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (etf_symbol, symbol)
);

INSERT INTO etf_holdings_cache_new (id, etf_symbol, symbol, name, weight, updated_at, created_at)
SELECT gen_ulid(), etf_symbol, symbol, name, weight, updated_at, updated_at
FROM etf_holdings_cache;

DROP TABLE etf_holdings_cache;

ALTER TABLE etf_holdings_cache_new RENAME TO etf_holdings_cache;

CREATE TABLE IF NOT EXISTS analyst_cache_new (
    id TEXT NOT NULL UNIQUE DEFAULT (gen_ulid()),
    symbol TEXT PRIMARY KEY,
    low REAL NOT NULL DEFAULT 0,
    mean REAL NOT NULL DEFAULT 0,
    median REAL NOT NULL DEFAULT 0,
    high REAL NOT NULL DEFAULT 0,
    num_analysts INTEGER NOT NULL DEFAULT 0,
    recommendation TEXT NOT NULL DEFAULT '',
    updated_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch())
);

INSERT INTO analyst_cache_new (id, symbol, low, mean, median, high, num_analysts, recommendation, updated_at, created_at)
SELECT gen_ulid(), symbol, low, mean, median, high, num_analysts, recommendation, updated_at, updated_at
FROM analyst_cache;

DROP TABLE analyst_cache;

ALTER TABLE analyst_cache_new RENAME TO analyst_cache;

CREATE TABLE IF NOT EXISTS financials_cache_new (
    id TEXT NOT NULL UNIQUE DEFAULT (gen_ulid()),
    symbol TEXT NOT NULL,
    period_type TEXT NOT NULL,
    end_date TEXT NOT NULL,
    total_revenue INTEGER NOT NULL DEFAULT 0,
    net_income INTEGER NOT NULL DEFAULT 0,
    gross_profit INTEGER NOT NULL DEFAULT 0,
    operating_income INTEGER NOT NULL DEFAULT 0,
    eps_estimate REAL NOT NULL DEFAULT 0,
    eps_actual REAL NOT NULL DEFAULT 0,
    eps_surprise_pct REAL NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (symbol, period_type, end_date)
);

INSERT INTO financials_cache_new (id, symbol, period_type, end_date, total_revenue, net_income, gross_profit, operating_income, eps_estimate, eps_actual, eps_surprise_pct, updated_at, created_at)
SELECT gen_ulid(), symbol, period_type, end_date, total_revenue, net_income, gross_profit, operating_income, eps_estimate, eps_actual, eps_surprise_pct, updated_at, updated_at
FROM financials_cache;

DROP TABLE financials_cache;

ALTER TABLE financials_cache_new RENAME TO financials_cache;
