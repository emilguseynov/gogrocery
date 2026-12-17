-- +goose Up
CREATE TYPE payment_status AS ENUM (
  'SUCCEEDED',
  'FAILED'
);

CREATE TYPE payment_transaction_type AS ENUM (
  'CAPTURE',
  'REFUND'
);

CREATE TABLE payments (
  id BIGINT NOT NULL GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  order_id BIGINT NOT NULL REFERENCES orders(id),
  amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
  status payment_status NOT NULL,
  UNIQUE (order_id)
);

CREATE TABLE payment_transactions (
  id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  payment_id BIGINT NOT NULL REFERENCES payments(id),
  type payment_transaction_type NOT NULL,
  amount_cents BIGINT NOT NULL CHECK (amount_cents > 0)
);

CREATE INDEX payment_transactions_payment_id_id_idx
  ON payment_transactions (payment_id, id);

-- +goose Down
DROP TABLE payment_transactions;
DROP TABLE payments;
DROP TYPE payment_transaction_type;
DROP TYPE payment_status;
