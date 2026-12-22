-- Chronos initial schema (M0.4 skeleton). The full PRD section 6 core
-- tables land in M1.1; this migration proves the embedded runner against
-- PostgreSQL 17 and reserves the schema-version machinery.

CREATE TABLE IF NOT EXISTS schema_version (
    version BIGINT PRIMARY KEY,
    dirty BOOLEAN NOT NULL DEFAULT FALSE,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON TABLE schema_version IS 'Chronos migration bookkeeping (M0.4 skeleton; golang-migrate owns schema_migrations separately)';
