-- +goose Up
CREATE TYPE order_status AS ENUM (
  'PLACED',
  'STORE_PROCESSING',
  'CONFIRMED',
  'AWAITING_PAYMENT',
  'READY_FOR_DELIVERY',
  'OUT_FOR_DELIVERY',
  'DELIVERED',
  'CANCELLED',
  'PAYMENT_FAILED'
);

CREATE TABLE orders (
  id BIGINT NOT NULL GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  customer_id BIGINT NOT NULL REFERENCES users(id),
  store_id BIGINT NOT NULL REFERENCES stores(id),
  status order_status NOT NULL,
  total_cents BIGINT NOT NULL CHECK (total_cents > 0)
);

CREATE TABLE order_items (
  order_id BIGINT REFERENCES orders(id),
  product_id BIGINT REFERENCES products(id),
  name TEXT NOT NULL CHECK (btrim(name) <> ''),
  measure_unit unit NOT NULL,
  quantity BIGINT NOT NULL CHECK (quantity > 0),
  fulfilled_quantity BIGINT NOT NULL DEFAULT 0 CHECK (fulfilled_quantity >= 0),
  price_cents BIGINT NOT NULL CHECK (price_cents >= 0),
  PRIMARY KEY (order_id, product_id),
  CHECK (fulfilled_quantity <= quantity)
);

CREATE TABLE order_status_history (
  id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  order_id BIGINT NOT NULL REFERENCES orders(id),
  from_status order_status,
  to_status order_status NOT NULL,
  actor_id BIGINT REFERENCES users(id),
  occurred_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (order_id, to_status),
  CHECK (from_status IS DISTINCT FROM to_status)
);

CREATE INDEX order_status_history_order_id_id_idx
  ON order_status_history (order_id, id);

CREATE TABLE inventory_movements (
  id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  store_id BIGINT NOT NULL,
  product_id BIGINT NOT NULL,
  order_id BIGINT NOT NULL REFERENCES orders(id),
  quantity_delta BIGINT NOT NULL CHECK (quantity_delta <> 0),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  FOREIGN KEY (store_id, product_id) REFERENCES inventory (store_id, product_id),
  UNIQUE (order_id, product_id),
  CHECK (quantity_delta < 0)
);

CREATE INDEX inventory_movements_stock_idx
  ON inventory_movements (store_id, product_id);

-- +goose Down
DROP TABLE inventory_movements;
DROP TABLE order_status_history;
DROP TABLE order_items;
DROP TABLE orders;
DROP TYPE order_status;


