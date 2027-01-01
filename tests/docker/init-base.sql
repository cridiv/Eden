CREATE TABLE orders (
    id INTEGER PRIMARY KEY,
    status TEXT NOT NULL,
    total INTEGER NOT NULL
);
ALTER TABLE orders REPLICA IDENTITY FULL;

CREATE TABLE jobs (
    id INTEGER PRIMARY KEY,
    kind TEXT NOT NULL,
    status TEXT NOT NULL
);
ALTER TABLE jobs REPLICA IDENTITY FULL;

CREATE TABLE schema_migrations (
    version TEXT PRIMARY KEY
);

CREATE TABLE audit_logs (
    msg TEXT NOT NULL
);

INSERT INTO orders (id, status, total) VALUES (1, 'pending', 4200);
