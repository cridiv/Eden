'use strict';

const express = require('express');
const { createPool } = require('./db');
const { checkout } = require('./checkout');

const port = Number(process.env.PORT || 8000);
const pool = createPool();
const app = express();
app.use(express.json());

app.get('/health', async (_req, res) => {
  try {
    await pool.query('SELECT 1');
    res.json({ status: 'ok' });
  } catch (err) {
    res.status(503).json({ status: 'error', error: err.message });
  }
});

app.get('/orders', async (_req, res, next) => {
  try {
    const { rows } = await pool.query(
      'SELECT id, customer, total_cents, status FROM orders ORDER BY id'
    );
    res.json(rows);
  } catch (err) {
    next(err);
  }
});

app.post('/orders', async (req, res, next) => {
  try {
    const { customer, total } = req.body || {};
    const result = checkout({ total, currency: 'USD' });
    const cents = Math.round(result.total * 100);
    const { rows } = await pool.query(
      'INSERT INTO orders (customer, total_cents, status) VALUES ($1, $2, $3) RETURNING id, customer, total_cents, status',
      [customer || 'anonymous', cents, 'pending']
    );
    res.status(201).json(rows[0]);
  } catch (err) {
    next(err);
  }
});

app.use((err, _req, res, _next) => {
  res.status(500).json({ error: err.message });
});

app.listen(port, () => {
  console.log(`eden demo-app listening on :${port}`);
});
