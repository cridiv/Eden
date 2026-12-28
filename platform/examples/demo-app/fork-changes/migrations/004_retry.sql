-- Fork A change: add the retry counter used by the updated checkout code.
ALTER TABLE orders ADD COLUMN IF NOT EXISTS retry_count INTEGER NOT NULL DEFAULT 0;
