-- +goose Up
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS location_lat        double precision,
    ADD COLUMN IF NOT EXISTS location_lon        double precision,
    ADD COLUMN IF NOT EXISTS location_accuracy_m double precision NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS location_place      text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS location_timezone   text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS location_source     text             NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS location_updated_at timestamptz;

-- +goose Down
ALTER TABLE users
    DROP COLUMN IF EXISTS location_updated_at,
    DROP COLUMN IF EXISTS location_source,
    DROP COLUMN IF EXISTS location_timezone,
    DROP COLUMN IF EXISTS location_place,
    DROP COLUMN IF EXISTS location_accuracy_m,
    DROP COLUMN IF EXISTS location_lon,
    DROP COLUMN IF EXISTS location_lat;
