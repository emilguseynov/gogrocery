-- +goose Up
CREATE TYPE unit as ENUM ('each', 'kg');

CREATE TABLE categories (
  id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name TEXT NOT NULL CHECK (btrim(name) <> '')
);

CREATE TABLE products (
  id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  name TEXT NOT NULL CHECK (btrim(name) <> ''),
  category_id BIGINT NOT NULL REFERENCES categories(id),
  measure_unit unit NOT NULL
);

CREATE TABLE store_products (
  store_id BIGINT NOT NULL REFERENCES stores(id),
  product_id BIGINT NOT NULL REFERENCES products(id),
  price_cents BIGINT NOT NULL CHECK (price_cents >= 0),
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  PRIMARY KEY(store_id, product_id)
);

-- +goose Down
DROP TABLE store_products;
DROP TABLE products;
DROP TABLE categories;
DROP TYPE unit;
