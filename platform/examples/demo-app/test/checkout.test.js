'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { checkout } = require('../src/checkout');

test('checkout totals an order', () => {
  const result = checkout({ total: 12.5 });
  assert.equal(result.total, 12.5);
  assert.equal(result.currency, 'USD');
});

test('checkout keeps the given currency', () => {
  assert.equal(checkout({ total: 3, currency: 'EUR' }).currency, 'EUR');
});

test('checkout rejects negative totals', () => {
  assert.throws(() => checkout({ total: -1 }), /non-negative/);
});
