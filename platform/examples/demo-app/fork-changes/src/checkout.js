'use strict';

// Fork A change: carry the order's retry_count into checkout so callers can
// retry failed charges.
function checkout(order) {
  const total = Number(order.total);
  if (!Number.isFinite(total) || total < 0) {
    throw new Error('order.total must be a non-negative number');
  }
  const retries = Number(order.retry_count ?? 0);
  if (!Number.isInteger(retries) || retries < 0) {
    throw new Error('order.retry_count must be a non-negative integer');
  }
  return { total, currency: order.currency || 'USD', retries };
}

module.exports = { checkout };
