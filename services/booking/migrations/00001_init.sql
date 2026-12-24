-- +goose Up
CREATE TYPE seat_status AS ENUM ('available', 'held', 'sold');
CREATE TYPE booking_status AS ENUM ('pending_payment', 'paid', 'expired', 'cancelled');

-- Salinan data konser yang dibutuhkan untuk menjual, diisi dari pesan event.published.
CREATE TABLE sales (
  event_id  uuid PRIMARY KEY,
  title     text NOT NULL,
  venue     text NOT NULL,
  starts_at timestamptz NOT NULL,
  opens_at  timestamptz NOT NULL,
  max_seats int NOT NULL CHECK (max_seats BETWEEN 1 AND 10)
);

CREATE TABLE bookings (
  id              uuid PRIMARY KEY,
  user_id         uuid NOT NULL,
  event_id        uuid NOT NULL REFERENCES sales (event_id),
  contact_email   text NOT NULL,
  status          booking_status NOT NULL DEFAULT 'pending_payment',
  total_idr       bigint NOT NULL DEFAULT 0 CHECK (total_idr >= 0),
  idempotency_key text NOT NULL,
  expires_at      timestamptz NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT bookings_idempotency UNIQUE (user_id, idempotency_key)
);
CREATE UNIQUE INDEX bookings_one_active ON bookings (user_id, event_id) WHERE status = 'pending_payment';
CREATE INDEX bookings_due ON bookings (expires_at) WHERE status = 'pending_payment';
CREATE INDEX bookings_event ON bookings (event_id, status);

CREATE TABLE seats (
  event_id   uuid NOT NULL REFERENCES sales (event_id),
  seat_id    uuid NOT NULL,
  label      text NOT NULL,
  price_idr  bigint NOT NULL CHECK (price_idr > 0),
  status     seat_status NOT NULL DEFAULT 'available',
  booking_id uuid REFERENCES bookings (id),
  version    bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (event_id, seat_id),
  CONSTRAINT seats_owner CHECK ((status = 'available') = (booking_id IS NULL))
);
CREATE INDEX seats_booking ON seats (booking_id) WHERE booking_id IS NOT NULL;

CREATE TABLE booking_seats (
  booking_id  uuid NOT NULL REFERENCES bookings (id),
  seat_id     uuid NOT NULL,
  label       text NOT NULL,
  price_idr   bigint NOT NULL,
  ticket_code text UNIQUE,
  PRIMARY KEY (booking_id, seat_id)
);

CREATE TABLE outbox (
  id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  msg_id       uuid NOT NULL UNIQUE,
  subject      text NOT NULL,
  payload      jsonb NOT NULL,
  headers      jsonb NOT NULL DEFAULT '{}',
  created_at   timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz
);
CREATE INDEX outbox_pending ON outbox (id) WHERE published_at IS NULL;
CREATE INDEX outbox_published ON outbox (published_at) WHERE published_at IS NOT NULL;

CREATE TABLE inbox (
  msg_id      text PRIMARY KEY,
  consumed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX inbox_consumed ON inbox (consumed_at);

CREATE TABLE dead_letters (
  msg_id    text PRIMARY KEY,
  subject   text NOT NULL,
  payload   bytea NOT NULL,
  error     text NOT NULL,
  failed_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE dead_letters, inbox, outbox, booking_seats, seats, bookings, sales;
DROP TYPE booking_status, seat_status;
