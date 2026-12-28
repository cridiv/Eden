'use strict';

// checkout computes the total for an order. It is dependency-free so it can be
// unit tested without a database.
function checkout(order) {
  const total = Number(order.total);
  if (!Number.isFinite(total) || total < 0) {
    throw new Error('order.total must be a non-negative number');
  }
  return { total, currency: order.currency || 'USD' };
}

module.exports = { checkout };
