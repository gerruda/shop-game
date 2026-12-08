PRAGMA foreign_keys = ON;
PRAGMA journal_mode = WAL;

CREATE TABLE IF NOT EXISTS game (
    id           INTEGER PRIMARY KEY CHECK (id = 1),
    stage        TEXT    NOT NULL DEFAULT 'stall' CHECK (stage IN ('stall', 'store', 'network')),
    day          INTEGER NOT NULL DEFAULT 1,
    player_money INTEGER NOT NULL DEFAULT 0,
    created_at   TEXT    NOT NULL DEFAULT (datetime('now'))
);

CREATE TABLE IF NOT EXISTS shop (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    name          TEXT    NOT NULL,
    kind          TEXT    NOT NULL DEFAULT 'stall' CHECK (kind IN ('stall', 'store')),
    opened_day    INTEGER NOT NULL DEFAULT 1,
    money         INTEGER NOT NULL DEFAULT 0 CHECK (money >= 0),
    initial_money INTEGER NOT NULL DEFAULT 0 CHECK (initial_money >= 0)
);

CREATE TABLE IF NOT EXISTS product (
    id                   INTEGER PRIMARY KEY AUTOINCREMENT,
    name                 TEXT    NOT NULL,
    unit                 TEXT    NOT NULL DEFAULT 'шт',
    buy_price            INTEGER NOT NULL CHECK (buy_price >= 0),
    sell_price           INTEGER NOT NULL CHECK (sell_price > 0),
    category             TEXT    NOT NULL DEFAULT 'прочее',
    available_from_stage TEXT    NOT NULL DEFAULT 'stall' CHECK (available_from_stage IN ('stall', 'store', 'network'))
);

CREATE TABLE IF NOT EXISTS inventory (
    shop_id    INTEGER NOT NULL REFERENCES shop(id) ON DELETE CASCADE,
    product_id INTEGER NOT NULL REFERENCES product(id),
    qty        INTEGER NOT NULL DEFAULT 0 CHECK (qty >= 0),
    PRIMARY KEY (shop_id, product_id)
);

CREATE TABLE IF NOT EXISTS operation (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    shop_id      INTEGER NOT NULL REFERENCES shop(id),
    type         TEXT    NOT NULL CHECK (type IN ('supply', 'sale', 'expense', 'withdrawal', 'auto_order', 'transfer')),
    product_id   INTEGER REFERENCES product(id),
    qty          INTEGER NOT NULL DEFAULT 0,
    unit_price   INTEGER NOT NULL DEFAULT 0,
    amount       INTEGER NOT NULL DEFAULT 0,
    counterparty TEXT    NOT NULL DEFAULT '',
    day          INTEGER NOT NULL,
    created_at   TEXT    NOT NULL DEFAULT (datetime('now')),
    note         TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_operation_shop_day ON operation(shop_id, day);
CREATE INDEX IF NOT EXISTS idx_operation_type     ON operation(type);
CREATE INDEX IF NOT EXISTS idx_operation_product  ON operation(product_id);

CREATE TABLE IF NOT EXISTS automation_rule (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    shop_id            INTEGER NOT NULL REFERENCES shop(id) ON DELETE CASCADE,
    product_id         INTEGER NOT NULL REFERENCES product(id),
    min_stock          INTEGER NOT NULL CHECK (min_stock >= 0),
    order_qty          INTEGER NOT NULL CHECK (order_qty > 0),
    enabled            INTEGER NOT NULL DEFAULT 1,
    last_triggered_day INTEGER,
    last_triggered_at  TEXT
);
CREATE INDEX IF NOT EXISTS idx_rule_shop ON automation_rule(shop_id);

CREATE TABLE IF NOT EXISTS demand_model (
    product_id  INTEGER PRIMARY KEY REFERENCES product(id),
    base_demand REAL    NOT NULL DEFAULT 5,
    weight      REAL    NOT NULL DEFAULT 1,
    window      INTEGER NOT NULL DEFAULT 7 CHECK (window > 0),
    updated_day INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS demand_history (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    product_id    INTEGER NOT NULL REFERENCES product(id),
    day           INTEGER NOT NULL,
    sold_qty      INTEGER NOT NULL,
    weight_before REAL    NOT NULL,
    weight_after  REAL    NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_demand_history_product ON demand_history(product_id, day);

CREATE TABLE IF NOT EXISTS customer (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS supplier (
    id   INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL
);
