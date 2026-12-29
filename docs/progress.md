# GroceryGo progress

Track implementation against the [implementation guide](grocerygo-implementation-guide.md) and the [Stage 1 guide](grocerygo-stage-1-implementation-guide.md).

**Now:** Stage 3, step 13. Move the HTTP routes and handlers to Gin while preserving paths, JSON and status codes.

## Stage 1: In-memory API

- [x] **1. Create the Go application.** `go.mod` and `cmd/api` start an HTTP server on `:8080`, or `HTTP_ADDR`.
- [x] **2. Health endpoint.** `GET /healthz` returns `{"status":"ok"}`. Ctrl+C shuts the server down.
- [x] **3. Sample stores and products.** Two active stores, one inactive store, store-specific cent prices, and one product with zero stock.
- [x] **4. Browse.** `GET /stores`, `GET /stores/{id}`, and `GET /stores/{id}/products` return the current price and availability. Inactive stores stay out of the list.
  - [x] Name search on the products endpoint. The catalog service already filters by name; the handler always passes an empty string.
- [x] **5. In-memory cart.** One cart per development customer and store. View it, add a product, change quantity, and remove a line. Reject non-positive quantities and products from another store.
  - [x] Domain, in-memory repository, and service: open, get, view with current prices, add, set quantity, remove.
  - [x] `POST` to create or open the active cart.
  - [x] `GET` the cart.
  - [x] Wire `POST /carts/{id}/items` to `AddItem`.
  - [x] Set quantity and remove item endpoints.
- [x] **6. Checkout.** Turn the cart into an order. Reject an empty cart. Copy name, unit, quantity, and price so a later catalog change does not rewrite the order. Total comes from those copied prices.
  - [x] Service checkout and order snapshot.
  - [x] Wire `POST /carts/{id}/checkout` to `Checkout`.
- [x] **7. Order status changes.** Start at `PLACED`. One function allows only legal moves, including `CANCELLED` and `PAYMENT_FAILED`. Record who changed the status when known. `DELIVERED` cannot go back to `READY_FOR_DELIVERY`.
- [x] **8. Store employee starts processing.** Sample employee, own store only, and only while the order is `PLACED`.
- [x] **9. Fulfill from stock.** Fulfill up to available quantity, record how many units were supplied, deduct stock once, and recalculate the total from fulfilled quantities. A mutex covers the update so two requests cannot spend the same stock.
- [x] **10. Simulated payment.** Success and failure are selectable. Payment status stays separate from order status. Capture and refund records reject a refund above the captured amount.
- [x] **11. Delivery status.** Sample operator. Delivery starts only after fulfillment and payment. Each change is recorded. A delivered order stays delivered.
- [x] **12. Consistent HTTP errors.** JSON with a short code and message. `400` invalid input, `404` missing record, `409` conflict. No internal error details.
  - [x] Every handler error is a JSON body with a short code and message. A `500` hides the cause.
  - [x] Reject invalid input before any change. A refund of zero or less returns `400`. Tests show that rejected cart, refund, and fulfillment requests leave stored data unchanged.
- [x] **13. Run instructions and API examples.** How to start, sample IDs, development identities, and the full flow. State that data resets on restart.

### Stage 1 is done when

- [x] The server starts locally and `/healthz` succeeds.
- [x] A customer can browse, fill a cart, and check out.
- [x] A store employee can fulfill all or part of an order without negative stock or product substitution.
- [x] Payment success and failure can both be shown.
- [x] An operator can advance delivery to `DELIVERED`.
- [x] Invalid requests return errors and do not leave data half changed.
- [x] The run instructions show the whole flow and say that data is temporary.

## Stage 2: PostgreSQL

- [x] **9. Schema and migrations.** Goose migrations for users, addresses, stores, memberships, categories, products, store products, carts, cart items, inventory, inventory movements, orders, order items, order status history, payments, and payment transactions. Addresses and delivery records are deferred; Stage 1 has neither. Seed is `seeds/stage1.sql`.
- [x] **10. PostgreSQL repositories.** `pgx` behind the existing interfaces. Rows map to domain values. SQL errors stay out of handlers and business rules.
  - [x] Handlers pass the request context through the services to catalog, cart, order and payment repositories. Unexpected failures return HTTP 500 without internal details.
  - [x] Shared behavior tests exercise both storage implementations. PostgreSQL tests verify constraints and error mapping in isolated schemas.
- [x] **11. Transactional fulfillment.** Lock inventory rows, recheck stock, deduct only fulfilled quantities, write movements, recalculate the total, and commit together. A retry does not deduct stock twice.
- [x] **12. Persist carts and orders.** Carts, orders, payments, delivery, and history survive a restart. Tests cover migrations, constraints, transactions, and concurrent inventory changes.

PostgreSQL is the default. See the [local setup](../README.md#run) for Compose, migrations and seeds. Use `GROCERY_STORAGE=memory` for a disposable database-free run.

### Stage 2 is done when

- [x] The README flow preserved carts, orders, stock, payments, refunds and delivery history after an API restart and a PostgreSQL container recreation with the same volume.
- [x] The HTTP contract is unchanged.
- [x] Inventory and order updates stay consistent under concurrent requests.

## Stage 3: Gin

- [ ] **13. Gin router.** Serve every current route with Gin. Handlers use Gin. Health and graceful shutdown stay. Domain, service, and repository packages do not import Gin. Paths, JSON, and status codes stay the same.
- [ ] **14. Gin middleware.** Panic recovery, request IDs, request logging, CORS, and request timeouts. Authentication and rate limiting are added in Stage 4, on this same Gin engine.

### Stage 3 is done when

- [ ] Every endpoint is served by Gin.
- [ ] The HTTP contract is unchanged.
- [ ] Business packages do not import Gin.
- [ ] Recovery, request IDs, request logging, CORS, and request timeouts run as Gin middleware.

## Stage 4: Safeguards

- [ ] **15. Authentication and authorization.** Registration, login, and roles for customers, store employees, store managers, and admins. Store membership is enforced with Gin middleware. The development customer header is gone.
- [ ] **16. Request safety and operations.** Field validation, idempotency keys for orders and payments, rate limiting on Gin, connection limits, and failure and latency tracking. Request IDs, request logging, and timeouts are already in place.

### Stage 4 is done when

- [ ] Clients can retry without creating duplicate orders or payments.
- [ ] Users only see data they are allowed to see.
- [ ] Operators can diagnose common failures from logs.

## Stage 5: Redis

- [ ] **17. Local Redis.** Compose service and environment configuration. If Redis is down, core operations still use PostgreSQL.
- [ ] **18. Catalog cache.** Cache-aside with a bounded TTL, versioned keys, hit and miss counts, and invalidation after catalog writes.
- [ ] **19. Cart cache.** Persist cart changes to PostgreSQL first, then refresh or drop the Redis key. Checkout always reads PostgreSQL.
- [ ] **20. Load comparison.** Same workload with and without Redis. Record throughput, p50/p95/p99, PostgreSQL load, hit rate, and behavior when Redis is down.

### Stage 5 is done when

- [ ] Catalog and cart reads use Redis.
- [ ] PostgreSQL stays authoritative.
- [ ] Invalidation and expiry work.
- [ ] Redis failure falls back to PostgreSQL.
- [ ] The load comparison is repeatable.

## Stage 6: Kafka

- [ ] **21. Events and topics.** Versioned events such as `OrderPlaced`, `OrderFulfilled`, `PaymentSucceeded`, and `DeliveryStatusChanged`, keyed by order ID when order matters.
- [ ] **22. Transactional outbox.** Write the outbox row in the same PostgreSQL transaction as the business change.
- [ ] **23. Publisher.** Read pending rows, publish, and mark published only after the broker acknowledges. Retries are safe.
- [ ] **24. Consumer.** Notification consumer off the request path. Handlers are idempotent. Failed events retry and then go to a dead letter.
- [ ] **25. Load comparison.** API latency, publish throughput, consumer lag, retries, and end-to-end delay, including broker or consumer interruption.

### Stage 6 is done when

- [ ] Business transactions write outbox records.
- [ ] Publication survives retries.
- [ ] Consumers handle duplicates.
- [ ] A lagging consumer recovers without blocking checkout.

## Stage 7: External providers

- [ ] Real payment or courier integration, only if it is in scope. Keep the simulated payment and delivery interfaces so providers can be added without changing order rules.
