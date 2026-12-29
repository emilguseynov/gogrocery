# GroceryGo — Step-by-Step Implementation Guide

This guide turns the GroceryGo high-level specification into an implementation sequence. Start with a single Go application and in-memory storage, then add PostgreSQL, Gin, Redis, and Kafka in that order. PostgreSQL, Gin, Redis, and Kafka are required project stages. The high-load tests will show what Redis and Kafka contribute.

## Recommended sequence

1. Build the application and business flows with in-memory repositories.
2. Add PostgreSQL persistence without changing the business rules or HTTP contract.
3. Replace the standard-library HTTP stack with Gin. Keep the HTTP contract. Business packages do not import Gin.
4. Add production basics such as authentication, idempotency, and operational visibility on that Gin server.
5. Add Redis for catalog and cart caching, then compare high-load results with the PostgreSQL-only baseline.
6. Add Kafka for durable asynchronous event delivery, then measure event throughput and consumer lag under load.

Keep one deployable application throughout the early stages. Organize code into business areas, but do not split it into services.

## Stage 1: Create the plain Go application

For a detailed, checkpoint-by-checkpoint plan covering package boundaries, domain rules, a proposed HTTP contract, a local end-to-end flow, and exit criteria, see the [Stage 1 implementation guide](grocerygo-stage-1-implementation-guide.md).

### 1. Set up the project

- Initialize the Go module and create a small application entry point under `cmd/api`.
- Use the Go standard library for configuration, logging, HTTP serving, and graceful shutdown in this stage. Gin is required later: Stage 3 adopts it after PostgreSQL. Business packages must not depend on the HTTP framework.
- Create only the packages needed to run the first flow. A reasonable start is `internal/domain`, `internal/service`, `internal/repository`, and `internal/handler/http`.
- Load settings such as the listen address from environment variables, with sensible local defaults.

### 2. Define the first business types

Begin with the concepts needed for shopping and fulfillment:

- Store and StoreProduct
- Product and Category
- Cart and CartItem
- Inventory
- Order, OrderItem, and OrderStatusHistory
- Payment and PaymentTransaction
- Delivery

Every price is USD. Keep money as an `int64` number of cents on the value that owns it, such as a store product or an order item. Do not add a `Price` struct or a currency field, and do not use floating-point numbers. Store measurement units explicitly. Preserve product name, unit, quantity, and price snapshots on order items so catalog edits do not rewrite order history.

An order item always refers to the product the customer requested. Fulfillment can fulfill all, some, or none of its requested quantity; it never replaces the product.

### 3. Add repository interfaces and in-memory implementations

Define interfaces around business operations rather than exposing storage details to services. Add in-memory implementations backed by maps and protect shared mutable state with mutexes.

Start with repositories for stores/catalog, carts, inventory, orders, and payments. Include a small local seed dataset so the API can be exercised without manual setup. Keep the interfaces narrow; avoid designing a generic data-access framework.

The in-memory implementations are temporary and process-local: data resets when the application restarts. Make this limitation clear in the local development instructions.

### 4. Implement store and catalog reads

Implement the minimum flows to:

- List active stores and retrieve store details.
- List a store's categories and products.
- Search or filter the store's products.
- Return current price and availability.

Use the seeded data and repository interfaces. Do not add a cache; the in-memory data is already local to the process.

### 5. Implement cart and checkout

Add operations to create or retrieve a customer's active, store-specific cart, add and remove products, and change quantities. At checkout:

- Confirm that the cart belongs to the customer and contains products from its store.
- Revalidate current product availability and prices.
- Create an order with immutable requested-product and price snapshots.
- Record the initial order status.

For the initial local build, customer identity can be supplied through a clearly marked development-only mechanism. Do not treat that mechanism as production authentication.

### 6. Implement inventory fulfillment without replacements

Allow store employees to begin processing an order and inspect current inventory. For each requested product:

- Fulfill up to the available requested quantity.
- Store the fulfilled quantity. The units the store cannot supply are the requested quantity minus that number.
- Deduct only the quantity actually fulfilled.
- Record an inventory movement and the fulfillment result.
- Calculate the final order total from fulfilled quantities and their applicable prices.

Update inventory, movement records, order items, and order status as one atomic operation. In memory, use a single lock around the operation so concurrent requests cannot oversell stock. PostgreSQL transactions and row-level locking will provide the corresponding guarantee later.

### 7. Add simulated payment and delivery flows

Implement simulated payment success and failure, capture, and refund records. Keep payment state separate from order state. Add delivery status updates by an operator or administrator and allow customers to retrieve the latest status.

Make state changes explicit and validate legal transitions in one place. Add status-history entries with the actor when one is known.

### 8. Expose and document the first API

Add HTTP handlers for the flows implemented so far under `internal/handler/http`. Handlers parse requests, validate basic input shape, call services, and map results to HTTP responses. `cmd/api` calls `internal/app` to register the handlers and run the server. Keep business decisions in services/domain code.

Document the API paths, request/response shapes, and error responses before adding more clients. Add a lightweight health endpoint and graceful shutdown. At this stage the app should run locally without PostgreSQL, Redis, Kafka, Docker, or external accounts.

**Stage 1 is complete when:** a developer can start the app, browse seeded catalog data, create a cart, check out, process inventory, simulate payment, and update delivery status. Restarting the process may reset data.

## Stage 2: Add PostgreSQL

For the project tasks in this stage, step by step, see the [Stage 2 study guide](grocerygo-stage-2-study-guide.md).

### 9. Design and migrate the relational schema

Use PostgreSQL as the persistent source of truth. Add Goose migrations for users, stores, memberships, categories, products, store products, carts, cart items, inventory, inventory movements, orders, order items, order status history, payments, and payment transactions. Addresses and delivery records wait for the stage that adds those features.

Use foreign keys, uniqueness constraints, check constraints, and indexes to enforce basic invariants. Do not create a product-substitution table or related fields. Keep each migration small enough to review and roll back safely where practical.

### 10. Add PostgreSQL repository adapters

Implement PostgreSQL repositories behind the existing interfaces, using `pgx` as selected in the project specification. Keep the in-memory adapters available for fast local examples if useful, but make PostgreSQL the normal application configuration once this stage is complete.

Repositories should map database rows to domain values. SQL and database-specific errors should not leak into HTTP handlers or business rules.

### 11. Make fulfillment transactional in PostgreSQL

In one database transaction:

1. Lock the relevant inventory rows.
2. Recheck stock against the order's requested quantities.
3. Deduct fulfilled quantities only.
4. Write inventory movements and order fulfillment quantities.
5. Recalculate the order total and update its state.
6. Commit all changes together.

Handle concurrent fulfillment requests safely. Make retries return a consistent result rather than applying the same stock deduction twice.

### 12. Move carts and orders to persistent storage

Persist carts, orders, payment state, delivery status, and history. Add database-backed tests for migrations, constraints, transactions, and concurrent inventory changes when implementing this stage. Provide a repeatable local database setup and seed path.

**Stage 2 is complete when:** restarting the application does not lose business data, the API contract remains stable, and inventory/order updates remain consistent under concurrent requests.

## Stage 3: Adopt Gin

Gin is required. The high-level specification selects it for HTTP routing and request handling. Adopt it only after PostgreSQL, once persistence and the HTTP contract are stable. Replace the standard-library router with Gin. Domain, service, and repository packages must not import Gin. Paths, JSON fields, and status codes stay the same.

### 13. Serve the API with Gin

Add `github.com/gin-gonic/gin`. Register every current route on a Gin engine in `internal/app`. Handlers under `internal/handler/http` use Gin's request and response types. Keep `GET /healthz` and graceful shutdown. The README examples and the handler tests keep the same contract.

### 14. Add Gin middleware

Register Gin middleware for panic recovery, request ID generation and propagation, request logging, CORS, and request timeouts. Do not keep a second `net/http` router beside Gin. Authentication, authorization, and rate limiting are also Gin middleware; add them in Stage 4, once accounts exist.

**Stage 3 is complete when:** every endpoint is served by Gin, the HTTP contract is unchanged, business packages do not import Gin, and recovery, request IDs, request logging, CORS, and request timeouts run as Gin middleware.

## Stage 4: Complete core product safeguards

### 15. Add real authentication and authorization

Implement registration, login, and role-based authorization for customers, store employees, store managers, and admins. Enforce store membership on every store-scoped operation with Gin middleware. Replace the development-only identity mechanism.

### 16. Add request safety and operational basics

- Validate request fields and return consistent error responses.
- Add idempotency keys to operations where client retries could create duplicate orders, payments, captures, or refunds.
- Add rate limiting as Gin middleware.
- Configure database connection limits. Request IDs, request logging, and request timeouts already run as Gin middleware from Stage 3.
- Track failures and latency for important flows.

**Stage 4 is complete when:** clients can retry safely, users can only access permitted data, and operators can diagnose common failures.

## Stage 5: Add Redis caching

Redis is a required integration in this project. Add it after PostgreSQL and Gin so there is a durable source of truth and a database-only baseline to compare against.

### 17. Add Redis to local development and configuration

Add Redis to the local Compose environment and configure its connection through environment variables. Keep startup and shutdown behavior explicit. If Redis is unavailable, the application should continue to serve core operations using PostgreSQL, with cache reads bypassed and cache writes skipped or retried safely.

### 18. Cache catalog reads

Implement cache-aside for popular store and product catalog reads:

1. Read the cache key in Redis.
2. On a hit, return the cached value.
3. On a miss, read PostgreSQL, populate Redis with a bounded TTL, and return the database result.
4. After a catalog write, invalidate the affected cache keys.

Use stable, versioned key names and record hit/miss counts. Keep cached values disposable and PostgreSQL authoritative.

### 19. Cache cart retrieval carefully

Add Redis caching for cart retrieval to exercise the cart-cache requirement. Persist cart changes to PostgreSQL first, then invalidate or refresh the corresponding Redis key. Give cart entries a TTL and always re-read the authoritative cart from PostgreSQL during checkout. This makes cache staleness observable without allowing a stale cached cart to determine the submitted order.

### 20. Establish the Redis load-test comparison

Run the same workload against PostgreSQL without the cache and with Redis enabled. Include catalog-heavy reads, cart reads, and a mixed workload with catalog writes. Record throughput, p50/p95/p99 latency, PostgreSQL load, Redis hit rate, and behavior during Redis failure or cache misses. Keep the workload, dataset, and application instance count comparable so the results are useful.

**Stage 5 is complete when:** catalog and cart reads use Redis, database writes remain authoritative, cache invalidation and expiry work, Redis failure degrades to PostgreSQL, and a repeatable comparison demonstrates the change under load.

## Stage 6: Add Kafka and reliable event processing

Kafka is also a required integration. Add it after PostgreSQL, Gin, and Redis. Kafka handles asynchronous event distribution; it does not replace PostgreSQL or synchronous calls between modules in the modular monolith.

### 21. Define event contracts and topics

Start with a small set of versioned business events, such as `OrderPlaced`, `OrderFulfilled`, `PaymentSucceeded`, and `DeliveryStatusChanged`. Include event ID, event type/version, aggregate ID, timestamp, and the business facts consumers need. Key events by order ID when per-order ordering matters.

Create only the topics needed by the first consumer, with a local development configuration that is easy to run. Keep event schemas separate from database row shapes and HTTP response models.

### 22. Add a transactional outbox in PostgreSQL

Do not publish to Kafka directly inside an order transaction. Add an `OutboxEvent` table and, in the same PostgreSQL transaction as each business change, write the corresponding event record. This prevents a committed order change from being lost when Kafka is temporarily unavailable.

### 23. Build the publisher worker

Add a background worker that reads pending outbox rows, publishes them to Kafka, and marks them published only after broker acknowledgment. Implement retries, bounded batches, logging, and visibility into the oldest pending event and publish failures. Make publishing safe to retry; consumers should expect duplicate delivery.

### 24. Add an asynchronous consumer

Start with a notification consumer that handles order, payment, and delivery events. Keep it separate from the API request path so an unavailable consumer does not block checkout. Store a processed-event identifier or otherwise make each handler idempotent before acknowledging the event. Add retry and dead-letter handling for events that repeatedly fail.

### 25. Establish the Kafka load-test comparison

Compare the synchronous baseline with event-driven notification processing. Drive order creation and event consumption under load, then record API throughput and latency, event publish throughput, consumer lag, retry counts, and end-to-end notification delay. Test broker or consumer interruption and recovery. Do not interpret high producer throughput alone as success if consumer lag grows without recovering.

**Stage 6 is complete when:** business transactions reliably create outbox records, Kafka publication survives retries, consumers handle duplicates safely, and asynchronous work can fall behind and recover without blocking core order APIs.

## Why this order

The order is **in-memory Go → PostgreSQL → Gin → safeguards → Redis → Kafka**.

- **PostgreSQL comes first** because it establishes durable state and the transaction boundary for carts, orders, inventory, and the outbox. It also gives you a meaningful no-cache baseline for load testing.
- **Gin comes immediately after PostgreSQL** because the specification requires it for routing and middleware, and by then the HTTP contract and the persistence boundary are stable. The router change stays separate from schema work. Authentication and rate limiting in the next stage attach to Gin instead of a second router.
- **Redis comes after safeguards** because it can be layered onto existing read paths without changing the order lifecycle. You can compare the same catalog and cart workload before and after caching, while keeping PostgreSQL authoritative. Redis cache-aside is a well-documented pattern for read-heavy data, but cache invalidation and staleness still need deliberate handling. [Redis cache-aside documentation](https://redis.io/docs/latest/develop/use-cases/cache-aside/)
- **Kafka comes after Redis** because it introduces asynchronous delivery, retries, duplicate processing, and consumer lag. The PostgreSQL outbox makes the database-to-broker handoff reliable; consumers must still be designed for retry and idempotency. Kafka's own documentation describes producer and consumer guarantees as separate concerns and explains the limits and mechanics of its transactions. [Apache Kafka design and delivery semantics](https://kafka.apache.org/design/)

Redis gives a clean read-performance experiment against the PostgreSQL baseline. Kafka later gives a separate throughput and decoupling experiment for background work. Both run on Gin. Implementing Kafka before the order and persistence flows are stable would make it harder to tell whether load-test results come from the business logic, database, broker, or consumers.

## Stage 7: Add external integrations only when required

Treat real payment processing and courier integration as separate later projects. Each changes the failure model and may require provider-specific idempotency, reconciliation, webhook validation, retries, and support workflows. Keep the simulated payment and administratively updated delivery interfaces behind service boundaries so a provider can be added later without changing order rules.

## Suggested implementation order at a glance

| Order | Deliverable | Main reason |
| --- | --- | --- |
| 1 | Go app, in-memory repositories, seeded catalog | Learn and validate the business flows quickly |
| 2 | Cart, checkout, inventory fulfillment, order lifecycle | Establish core product behavior before infrastructure |
| 3 | Simulated payments and delivery | Complete the end-to-end order journey |
| 4 | PostgreSQL, migrations, persistent repositories | Make data durable and concurrency-safe |
| 5 | Gin router and middleware | Serve the stable HTTP contract on the required framework |
| 6 | Authentication, authorization, idempotency, rate limiting | Make the core safe to operate and expose |
| 7 | Redis catalog and cart caches | Compare read-heavy workloads against the PostgreSQL baseline |
| 8 | PostgreSQL outbox, Kafka publisher, and consumer | Exercise reliable asynchronous delivery and consumer scaling |
| 9 | Real payment or courier provider, if in scope | Integrate external business dependencies deliberately |

## Advice on the architecture

For this pet project, implement PostgreSQL first, Gin second, Redis third, and Kafka fourth. Gin is mandatory and is not a load-test checkpoint. The comparable checkpoints stay: in-memory behavior, durable PostgreSQL behavior, PostgreSQL with Redis caching, and PostgreSQL with Redis plus Kafka-driven background processing. Keep the core business rules stable across those checkpoints so the high-load tests can show how each infrastructure layer changes throughput, latency, resource use, and recovery behavior.
