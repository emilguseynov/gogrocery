BEGIN;

INSERT INTO users (id, name, role) VALUES
  (1, 'dev-customer', 'customer'),
  (2, 'dev-employee', 'employee'),
  (3, 'dev-operator', 'operator')
ON CONFLICT (id) DO NOTHING;

INSERT INTO stores (id, name, is_active) VALUES
  (1, 'Downtown Market', TRUE),
  (2, 'Riverside Market', TRUE),
  (3, 'Closed Corner', FALSE)
ON CONFLICT (id) DO NOTHING;

INSERT INTO memberships (user_id, store_id) VALUES
  (2, 1)
ON CONFLICT (user_id, store_id) DO NOTHING;

INSERT INTO categories (id, name) OVERRIDING SYSTEM VALUE VALUES
  (1, 'Produce'),
  (2, 'Dairy')
ON CONFLICT (id) DO NOTHING;

INSERT INTO products (id, name, category_id, measure_unit) OVERRIDING SYSTEM VALUE VALUES
  (1, 'Banana', 1, 'kg'),
  (2, 'Milk', 2, 'each'),
  (3, 'Eggs', 2, 'each')
ON CONFLICT (id) DO NOTHING;

INSERT INTO store_products (store_id, product_id, price_cents, is_active) VALUES
  (1, 1, 129, TRUE),
  (2, 1, 149, TRUE),
  (1, 2, 399, TRUE),
  (2, 2, 349, TRUE),
  (1, 3, 499, TRUE),
  (3, 2, 299, TRUE)
ON CONFLICT (store_id, product_id) DO NOTHING;

INSERT INTO inventory (store_id, product_id, quantity) VALUES
  (1, 1, 40),
  (2, 1, 25),
  (1, 2, 12),
  (2, 2, 8),
  (1, 3, 0),
  (3, 2, 4)
ON CONFLICT (store_id, product_id) DO NOTHING;

SELECT setval(pg_get_serial_sequence('users', 'id'), (SELECT MAX(id) FROM users));
SELECT setval(pg_get_serial_sequence('stores', 'id'), (SELECT MAX(id) FROM stores));
SELECT setval(pg_get_serial_sequence('categories', 'id'), (SELECT MAX(id) FROM categories));
SELECT setval(pg_get_serial_sequence('products', 'id'), (SELECT MAX(id) FROM products));

COMMIT;
