-- +goose Up
-- Some schema-2 deployments already added this column on startup.
ALTER TABLE programs ADD COLUMN IF NOT EXISTS metadata TEXT NOT NULL DEFAULT '{}';
