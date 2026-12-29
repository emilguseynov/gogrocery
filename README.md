# GroceryGo

GroceryGo is a small HTTP API for browsing a grocery catalog, filling a cart, checking out, fulfilling an order, paying, and marking delivery. PostgreSQL stores the catalog, stock, carts, orders, payments and status history across restarts.

Prices are integer cents (`priceCents`, `totalCents`, `amountCents`). There are no floating-point prices.

## Run

Install Go, Docker Compose, Goose and the PostgreSQL client (`psql`). From the repository root, start the local database and initialize it once. The sample credentials in [.env.example](.env.example) match the local Compose service.

```bash
docker compose -f deployments/compose.yaml up -d --wait
export DATABASE_URL='postgres://gogrocery:gogrocery@127.0.0.1:5432/gogrocery?sslmode=disable'
goose -dir migrations postgres "$DATABASE_URL" up
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f seeds/stage1.sql
```

The server reads exported variables directly and checks connectivity at startup. In a new shell, export `DATABASE_URL` again. To start the API with the existing data, run

```bash
go run ./cmd/api
```

The server listens on `:8080`. Set `HTTP_ADDR` to use another address (for example `HTTP_ADDR=:9090 go run ./cmd/api`). Ctrl+C shuts it down.

Check that it is up:

```bash
curl -s http://localhost:8080/healthz
```

```json
{"status":"ok"}
```

### Restart or reset

`docker compose -f deployments/compose.yaml down` stops the database and keeps its named volume. Run the same `up -d --wait` command to bring it back. To **delete all local Compose data**, stop the API, run `docker compose -f deployments/compose.yaml down -v`, then repeat initialization.

The walkthrough assumes a newly seeded database. For an in-memory walkthrough without PostgreSQL, run `GROCERY_STORAGE=memory go run ./cmd/api`. Only this mode resets all data on server restart.

### Transactions and tests

Fulfillment locks the order and active inventory rows, then commits stock deductions, movements, fulfilled quantities, total, status and history together. A repeated request returns HTTP 409. Checkout creates the order and clears the cart in one transaction. Payment locks the order and commits the payment, any capture, the order status and its history together.

Without `TEST_DATABASE_URL`, `go test ./...` runs the in-memory tests and skips PostgreSQL tests. To include repository and HTTP integration tests, export `TEST_DATABASE_URL` for a test database where your role can create schemas. For the local development database, use `export TEST_DATABASE_URL="$DATABASE_URL"`. Each call to `testutil.NewTestPool(t)` migrates and seeds an isolated schema and drops it after the test.

```bash
go test -race -count=2 -shuffle=on ./...
go test -race -count=25 -run TestPostgres ./internal/app
```

## Project layout

The project follows the [Go project layout](https://github.com/golang-standards/project-layout) convention. [cmd/api](cmd/api) starts the server. Private code lives under `internal/`.

```text
internal/
├── app/                 Server lifecycle and route registration
├── domain/              Business entities and rules
├── handler/http/        HTTP requests, responses, and development identities
├── repository/          Storage interfaces and shared errors
│   ├── memory/          In-memory stores and sample catalog
│   └── postgres/        PostgreSQL connection pool and SQL implementations
└── service/             Cart, catalog, order, payment, and delivery operations
```

Start at [app/router.go](internal/app/router.go) to see how handlers share services and repositories. To trace fulfillment, follow [the HTTP handler](internal/handler/http/order.go) into [the service](internal/service/order.go) and [the order rules](internal/domain/order.go).

Run `go test ./...` without a database. Tests live beside the code they exercise.

## Development identities

These headers are fixed stand-ins. They are not login.

| Who | Header | Id | Notes |
| --- | --- | --- | --- |
| Customer | `X-Dev-Customer-Id: 1` | 1 | `dev-customer`. Required for carts, checkout, payment, and refunds. |
| Employee | `X-Dev-Employee-Id: 2` | 2 | `dev-employee`, store 1 (Downtown Market) only. Required to start processing and to fulfill. |
| Operator | `X-Dev-Operator-Id: 3` | 3 | `dev-operator`. Required to move delivery status. |

## Sample catalog

Active stores are listed by `GET /stores`. Closed Corner is inactive, so that list omits it and `GET /stores/3` is a 404.

| Id | Store | Active |
| --- | --- | --- |
| 1 | Downtown Market | yes |
| 2 | Riverside Market | yes |
| 3 | Closed Corner | no |

| Id | Product | Category | Unit |
| --- | --- | --- | --- |
| 1 | Banana | Produce | kg |
| 2 | Milk | Dairy | each |
| 3 | Eggs | Dairy | each |

Stock and price depend on the store:

| Store | Product | `priceCents` | Quantity |
| --- | --- | --- | --- |
| Downtown Market (1) | Banana | 129 | 40 |
| Riverside Market (2) | Banana | 149 | 25 |
| Downtown Market (1) | Milk | 399 | 12 |
| Riverside Market (2) | Milk | 349 | 8 |
| Downtown Market (1) | Eggs | 499 | 0 |
| Closed Corner (3) | Milk | 299 | 4 |

Eggs at Downtown Market is the zero-stock product. Its offer is active and `available` is false. A line the store cannot supply stays at `fulfilledQuantity` 0 and is not replaced. If every line is like that, fulfillment is rejected and the order stays `STORE_PROCESSING` with its checkout total.

`GET /stores/{id}/products` takes an optional `name` query. The match is a case-insensitive substring of the product name.

## Full flow

### 1. Health, stores, and products

```bash
curl -s http://localhost:8080/healthz
```

```bash
curl -s http://localhost:8080/stores
```

```bash
curl -s http://localhost:8080/stores/1
```

```bash
curl -s http://localhost:8080/stores/1/products
```

```bash
curl -s --get --data-urlencode name=Ban http://localhost:8080/stores/1/products
```

The name search returns Banana at Downtown Market (`id` 1, `priceCents` 129, `available` true). Eggs is in the unfiltered list with `available` false.

### 2. Open a cart and add Banana

Customer 1, Downtown Market. Two kilograms of Banana are fully in stock (40 on hand).

```bash
curl -s -X POST http://localhost:8080/carts \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Customer-Id: 1' \
  -d '{"storeId":1}'
```

The response `id` is the cart id. With fresh sample data it is `1`.

```bash
curl -s -X POST http://localhost:8080/carts/1/items \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Customer-Id: 1' \
  -d '{"productId":1,"quantity":2}'
```

```bash
curl -s http://localhost:8080/carts/1 \
  -H 'X-Dev-Customer-Id: 1'
```

`totalCents` is 258 (2 × 129).

### 3. Check out

```bash
curl -s -X POST http://localhost:8080/carts/1/checkout \
  -H 'X-Dev-Customer-Id: 1'
```

The response `id` is the order id. With fresh sample data it is `1`. Status is `PLACED`. Names, units, quantities, and prices are copied onto the order. Checkout clears the cart lines and leaves the cart in place, so the same cart can be filled again. The total is computed from those copied prices.

### 4. Employee starts processing and fulfills

Employee 2 can process only Downtown Market orders.

```bash
curl -s -X POST http://localhost:8080/orders/1/processing \
  -H 'X-Dev-Employee-Id: 2'
```

Status becomes `STORE_PROCESSING`.

```bash
curl -s -X POST http://localhost:8080/orders/1/fulfillment \
  -H 'X-Dev-Employee-Id: 2'
```

Fulfillment takes no body. For each line it supplies `min(requested, stock on hand)`, reduces stock by that amount, and sets `fulfilledQuantity`. The order total is recalculated from fulfilled units only, and that total stays above zero. This Banana line is filled in full (`fulfilledQuantity` 2 of `quantity` 2) and status becomes `CONFIRMED`. A second fulfillment call does not reduce stock again.

Partial fulfillment and a zero-stock shortfall are in the second order below.

### 5. Payment success

`succeed` chooses the simulated outcome. Success captures `totalCents` and moves the order through `AWAITING_PAYMENT` to `READY_FOR_DELIVERY`. Payment status (`SUCCEEDED` or `FAILED`) stays separate from the order status.

```bash
curl -s -X POST http://localhost:8080/orders/1/payment \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Customer-Id: 1' \
  -d '{"succeed": true}'
```

```bash
curl -s http://localhost:8080/orders/1/payment \
  -H 'X-Dev-Customer-Id: 1'
```

### 6. Delivery

The operator may move a paid, ready order to `OUT_FOR_DELIVERY` and then to `DELIVERED`. Each step is one request. A delivered order stays delivered.

```bash
curl -s -X POST http://localhost:8080/orders/1/delivery \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Operator-Id: 3' \
  -d '{"status":"OUT_FOR_DELIVERY"}'
```

```bash
curl -s -X POST http://localhost:8080/orders/1/delivery \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Operator-Id: 3' \
  -d '{"status":"DELIVERED"}'
```

```bash
curl -s http://localhost:8080/orders/1/delivery \
  -H 'X-Dev-Operator-Id: 3'
```

### 7. Refund

Refunds are recorded on the payment and do not change the order. `amountCents` cannot exceed the amount still captured (258 for this order). This refunds 129 cents:

```bash
curl -s -X POST http://localhost:8080/orders/1/payment/refunds \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Customer-Id: 1' \
  -d '{"amountCents":129}'
```

### 8. Shortfall, then a failed payment

Use the same cart after checkout emptied it. Milk at Downtown Market has 12 units. Eggs there has 0. Request 15 Milk and 2 Eggs.

```bash
curl -s -X POST http://localhost:8080/carts/1/items \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Customer-Id: 1' \
  -d '{"productId":2,"quantity":15}'
```

```bash
curl -s -X POST http://localhost:8080/carts/1/items \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Customer-Id: 1' \
  -d '{"productId":3,"quantity":2}'
```

```bash
curl -s -X POST http://localhost:8080/carts/1/checkout \
  -H 'X-Dev-Customer-Id: 1'
```

With fresh sample data this order id is `2`.

```bash
curl -s -X POST http://localhost:8080/orders/2/processing \
  -H 'X-Dev-Employee-Id: 2'
```

```bash
curl -s -X POST http://localhost:8080/orders/2/fulfillment \
  -H 'X-Dev-Employee-Id: 2'
```

Milk is a partial fulfillment: `quantity` 15 and `fulfilledQuantity` 12, and Downtown Market Milk stock becomes 0. Eggs is a total shortfall: `quantity` 2 and `fulfilledQuantity` 0. No other product replaces Eggs. `totalCents` becomes 4788 (12 × 399). Status is `CONFIRMED`.

Record a failed payment. The order ends as `PAYMENT_FAILED` and cannot be moved to `OUT_FOR_DELIVERY` or `DELIVERED`.

```bash
curl -s -X POST http://localhost:8080/orders/2/payment \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Customer-Id: 1' \
  -d '{"succeed": false}'
```

## Errors

Every error is JSON with `code` and `message` only. Invalid input is `400` (`invalid_request`). A missing cart, store, product line, order, or payment is `404` (`not_found`). A conflict with the current cart or order is `409` (`cart_empty`, `invalid_status_change`, or `refund_exceeds_captured`).

```bash
curl -s -i http://localhost:8080/stores/99
```

`404` `{"code":"not_found","message":"No store with this id"}`. Closed Corner (`GET /stores/3`) uses the same response because inactive stores are hidden.

```bash
curl -s -i -X POST http://localhost:8080/carts/1/items \
  -H 'Content-Type: application/json' \
  -H 'X-Dev-Customer-Id: 1' \
  -d '{"productId":1,"quantity":0}'
```

`400` `{"code":"invalid_request","message":"quantity must be positive"}`.

```bash
curl -s -i -X POST http://localhost:8080/carts/1/checkout \
  -H 'X-Dev-Customer-Id: 1'
```

After the second checkout the cart is empty again, so this is `409` `{"code":"cart_empty","message":"cart is empty"}`.
