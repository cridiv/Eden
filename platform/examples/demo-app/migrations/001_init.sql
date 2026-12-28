CREATE TABLE IF NOT EXISTS orders (
  id SERIAL PRIMARY KEY,
  customer TEXT NOT NULL,
  total_cents INTEGER NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending'
);

-- Logical decoding needs full old rows to merge row changes by primary key.
ALTER TABLE orders REPLICA IDENTITY FULL;
