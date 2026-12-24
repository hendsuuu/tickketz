-- +goose Up
CREATE TYPE user_role AS ENUM ('buyer', 'admin', 'simulated');

CREATE TABLE users (
  id            uuid PRIMARY KEY,
  email         text NOT NULL,
  password_hash text NOT NULL,
  role          user_role NOT NULL DEFAULT 'buyer',
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX users_email ON users (lower(email));
CREATE INDEX users_simulated ON users (created_at) WHERE role = 'simulated';

-- +goose Down
DROP TABLE users;
DROP TYPE user_role;
