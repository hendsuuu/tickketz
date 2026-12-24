-- +goose Up
CREATE TABLE deliveries (
  booking_id   uuid NOT NULL,
  kind         text NOT NULL CHECK (kind IN ('ticket', 'refund_notice')),
  recipient    text NOT NULL,
  payload      jsonb,
  attempts     int NOT NULL DEFAULT 0,
  next_attempt timestamptz NOT NULL DEFAULT now(),
  created_at   timestamptz NOT NULL DEFAULT now(),
  sent_at      timestamptz,
  PRIMARY KEY (booking_id, kind),
  -- Isi surat memuat kode tiket, jadi dihapus begitu terkirim.
  CONSTRAINT deliveries_payload CHECK ((sent_at IS NULL) = (payload IS NOT NULL))
);
CREATE INDEX deliveries_pending ON deliveries (next_attempt) WHERE sent_at IS NULL;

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
DROP TABLE dead_letters, inbox, deliveries;
