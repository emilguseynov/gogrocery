-- +goose Up
CREATE TABLE inventory (
  store_id BIGINT NOT NULL,
  product_id BIGINT NOT NULL,
  quantity BIGINT NOT NULL CHECK (quantity >= 0),
  PRIMARY KEY (store_id, product_id),
  FOREIGN KEY (store_id, product_id) REFERENCES store_products (store_id, product_id)
);

-- +goose Down
DROP TABLE inventory;
