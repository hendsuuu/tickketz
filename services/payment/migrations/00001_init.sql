-- +goose Up
CREATE TYPE payment_status AS ENUM
  ('pending', 'succeeded', 'failed', 'voided', 'refund_pending', 'refunded');

CREATE TABLE payments (
  id              uuid PRIMARY KEY,
  booking_id      uuid NOT NULL UNIQUE,
  user_id         uuid NOT NULL,
  amount_idr      bigint NOT NULL CHECK (amount_idr > 0),
  status          payment_status NOT NULL DEFAULT 'pending',
  provider        text NOT NULL,
  provider_ref    text UNIQUE,
  redirect_url    text,
  refund_attempts int NOT NULL DEFAULT 0,
  refund_after    timestamptz NOT NULL DEFAULT now(),
  expires_at      timestamptz NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT payments_charge CHECK ((provider_ref IS NULL) = (redirect_url IS NULL))
);
CREATE INDEX payments_refund ON payments (refund_after) WHERE status = 'refund_pending';

CREATE TABLE provider_notifications (
  dedupe_key  text PRIMARY KEY,
  payment_id  uuid NOT NULL REFERENCES payments (id),
  payload     jsonb NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now()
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
DROP TABLE dead_letters, inbox, outbox, provider_notifications, payments;
DROP TYPE payment_status;
