'use strict';

const { Pool } = require('pg');

// createPool reads the Postgres connection string from DATABASE_URL, the name
// declared under database.postgres.url_env in eden.yaml.
function createPool() {
  const connectionString = process.env.DATABASE_URL;
  if (!connectionString) {
    throw new Error('DATABASE_URL is not set');
  }
  return new Pool({ connectionString });
}

module.exports = { createPool };
