-- Схема системи бронювання. Перетин бронювань однієї кімнати забороняє сама БД
-- (exclusion constraint по діапазону часу), тож правило діє навіть при паралельних запитах.
CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE IF NOT EXISTS rooms (
    id        BIGSERIAL PRIMARY KEY,
    name      TEXT    NOT NULL,
    floor     INTEGER NOT NULL,
    capacity  INTEGER NOT NULL CHECK (capacity BETWEEN 1 AND 200)
);
CREATE UNIQUE INDEX IF NOT EXISTS rooms_name_uq ON rooms (lower(name));

CREATE TABLE IF NOT EXISTS bookings (
    id         BIGSERIAL PRIMARY KEY,
    room_id    BIGINT      NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
    title      TEXT        NOT NULL,
    organizer  TEXT        NOT NULL,
    during     TSTZRANGE   NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT bookings_no_overlap EXCLUDE USING gist (room_id WITH =, during WITH &&)
);
CREATE INDEX IF NOT EXISTS bookings_during_idx ON bookings USING gist (during);
