-- +goose Up
CREATE TYPE event_status AS ENUM ('draft', 'published');

CREATE TABLE events (
  id                 uuid PRIMARY KEY,
  title              text NOT NULL,
  venue              text NOT NULL,
  starts_at          timestamptz NOT NULL,
  sale_opens_at      timestamptz NOT NULL,
  max_seats_per_user int NOT NULL CHECK (max_seats_per_user BETWEEN 1 AND 10),
  status             event_status NOT NULL DEFAULT 'draft',
  simulation         boolean NOT NULL DEFAULT false,
  created_at         timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT events_sale_before_start CHECK (sale_opens_at < starts_at)
);
CREATE INDEX events_catalog ON events (starts_at) WHERE status = 'published' AND NOT simulation;

CREATE TABLE sections (
  id        uuid PRIMARY KEY,
  event_id  uuid NOT NULL REFERENCES events (id),
  position  int NOT NULL,
  name      text NOT NULL,
  price_idr bigint NOT NULL CHECK (price_idr > 0),
  UNIQUE (id, event_id),
  UNIQUE (event_id, name),
  UNIQUE (event_id, position)
);

CREATE TABLE seats (
  id         uuid PRIMARY KEY,
  event_id   uuid NOT NULL,
  section_id uuid NOT NULL,
  label      text NOT NULL,
  row_no     int NOT NULL,
  col_no     int NOT NULL,
  FOREIGN KEY (section_id, event_id) REFERENCES sections (id, event_id),
  UNIQUE (event_id, label),
  UNIQUE (event_id, row_no, col_no)
);
CREATE INDEX seats_section ON seats (section_id);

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

-- +goose Down
DROP TABLE outbox, seats, sections, events;
DROP TYPE event_status;
