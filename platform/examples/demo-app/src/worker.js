'use strict';

const { createPool } = require('./db');

const intervalMs = Number(process.env.WORKER_INTERVAL_MS || 2000);
const pool = createPool();

// once claims pending orders in small batches and marks them notified.
async function once() {
  const { rows } = await pool.query(
    "UPDATE orders SET status = 'notified' WHERE id IN (SELECT id FROM orders WHERE status = 'pending' ORDER BY id LIMIT 10) RETURNING id, customer"
  );
  for (const row of rows) {
    console.log(`[worker] notified order ${row.id} for ${row.customer}`);
  }
  return rows.length;
}

async function loop() {
  for (;;) {
    try {
      await once();
    } catch (err) {
      console.error(`[worker] tick failed: ${err.message}`);
    }
    await new Promise((resolve) => setTimeout(resolve, intervalMs));
  }
}

loop();
