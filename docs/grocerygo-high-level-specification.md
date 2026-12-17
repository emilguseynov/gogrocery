# GroceryGo --- High-Level Project Specification

**Status:** V1 scope defined\
**Architecture:** Modular monolith\
**Document purpose:** Describe the product, its business capabilities,
architectural direction, technology choices, and future scope. This is a
high-level specification, not an implementation guide.

------------------------------------------------------------------------

## 1. Product overview

**GroceryGo** is a multi-store grocery delivery marketplace connecting
customers with grocery stores.

Customers can discover stores, browse product catalogs, create shopping
carts, place orders, and track deliveries. Stores manage their catalogs,
prices, inventory, and order fulfillment. The platform supports
simulated payments and administratively managed delivery status updates.

Each order belongs to exactly one store.

### 1.1 User roles

  -----------------------------------------------------------------------
  Role                                Responsibilities
  ----------------------------------- -----------------------------------
  Customer                            Browse stores and products, manage
                                      a cart, place orders, pay, and
                                      track orders

  Store Manager                       Manage store operations, catalog,
                                      inventory, and store employees

  Store Employee                      Process orders, verify
                                      availability, manage inventory, and
                                      prepare orders

  Admin                               Manage platform-wide users and
                                      stores
  -----------------------------------------------------------------------

Store-level permissions are associated with store memberships. A user
may have memberships in multiple stores.

------------------------------------------------------------------------

## 2. Functional requirements

### 2.1 Authentication and users

-   Customer registration and login.
-   Authentication and role-based authorization.
-   User profile management.
-   Delivery address management.
-   Store employee membership and access to assigned stores.
-   Platform administration of users and stores.

### 2.2 Stores and catalog

-   List and discover active stores.
-   View store details.
-   Manage store availability.
-   Browse products by store and category.
-   Search and filter products.
-   View product details, current price, and availability.
-   Manage product descriptions, categories, prices, and store listings.

A product represents a global product description. A store product
represents that product as offered by a particular store. Prices and
stock levels are specific to each store.

### 2.3 Shopping cart

-   Create and manage a customer's active cart.
-   Add and remove products.
-   Change product quantities.
-   Retrieve cart contents and calculated totals.
-   Persist carts in PostgreSQL.
-   Use Redis to accelerate cart retrieval.

Each active cart belongs to one customer and one store. Cart contents
and prices are revalidated during checkout. PostgreSQL is the source of
truth; Redis is a rebuildable cache.

### 2.4 Orders

-   Create an order from a customer's cart.
-   View order details and order history.
-   Cancel orders when permitted by their current state.
-   Allow store employees to view and process orders belonging to their
    store.
-   Record order status history.
-   Preserve requested product, quantity, and price information as an
    order snapshot.

### 2.5 Inventory and fulfillment

Inventory is flexible: the customer requests products and quantities,
while the store verifies actual availability during order processing.

-   Store employees initiate order processing.
-   The system checks available stock.
-   The system fulfills the originally requested product where stock is
    available.
-   The system may partially fulfill the requested quantity. The units
    it cannot supply are the requested quantity minus the fulfilled
    quantity.
-   Inventory changes are recorded with an audit trail.
-   Inventory updates and corresponding movement records are committed
    transactionally.

Inventory is not reserved when an item is added to a cart or when
checkout is submitted. Stock is deducted during store fulfillment.

### 2.6 Payments

Payments are simulated; no real payment provider is integrated in V1.

The payment domain supports:

-   Payment creation.
-   Simulated successful and failed payment outcomes.
-   Payment capture.
-   Refunds, including partial refunds as a future-compatible
    capability.
-   Payment transaction history.
-   Idempotent payment operations.

Payment state is independent of order state. A failed payment is not
equivalent to a cancelled order.

### 2.7 Delivery

Delivery is simulated and managed administratively.

-   Store employees mark orders as ready for delivery.
-   An operator or administrator updates delivery status.
-   Customers can retrieve the current delivery and order status.

V1 does not require courier accounts, external delivery providers, GPS
tracking, or route optimization.

### 2.8 Notifications

The platform should support notifications for relevant order and payment
events. The initial implementation may use a simple notification
mechanism; external notification providers are not required for V1.

------------------------------------------------------------------------

## 3. Core business workflows

### 3.1 Product discovery

1.  Customer discovers and selects a store.
2.  Customer browses the store's catalog.
3.  Customer searches or filters products.
4.  The platform returns product information, prices, and availability.

### 3.2 Shopping and checkout

1.  Customer adds products to a store-specific cart.
2.  Cart changes are persisted in PostgreSQL.
3.  Redis may serve cached cart data.
4.  Customer submits checkout.
5.  The platform validates cart ownership, store membership of products,
    current prices, and other checkout requirements.
6.  The platform creates an order containing requested product and price
    snapshots.
7.  The order is made available for store processing.

### 3.3 Store fulfillment

1.  Store employee starts processing an order.
2.  The system checks actual inventory.
3.  The system determines how much of each requested product is
    available to fulfill.
4.  The final order amount is calculated from fulfilled quantities of
    the requested products.
5.  Inventory changes and fulfillment records are committed
    transactionally.
6.  The order proceeds to payment.

### 3.4 Payment

1.  The platform initiates a simulated payment for the final order
    amount.
2.  The simulated provider returns a success or failure result.
3.  The payment and order states are updated accordingly.
4.  Payment outcomes can trigger asynchronous events and notifications.

### 3.5 Delivery

1.  The store marks a paid, fulfilled order as ready.
2.  An operator updates delivery status.
3.  The customer can retrieve the current status.
4.  The order is completed when delivery is marked as delivered.

------------------------------------------------------------------------

## 4. Order lifecycle

The order lifecycle is managed as a state machine. Only valid
transitions are permitted.

Typical successful flow:

1.  `PLACED`
2.  `STORE_PROCESSING`
3.  `CONFIRMED`
4.  `AWAITING_PAYMENT`
5.  `READY_FOR_DELIVERY`
6.  `OUT_FOR_DELIVERY`
7.  `DELIVERED`

Other terminal or exceptional states include:

-   `CANCELLED`
-   `PAYMENT_FAILED`

The payment lifecycle is separate from the order lifecycle. The system
must define valid transitions and cancellation rules for each order
state. The order's status history records state changes and the actor
responsible where applicable.

------------------------------------------------------------------------

## 5. Domain model

The initial relational model is organized around these business
entities.

  -----------------------------------------------------------------------
  Domain                  Main entities           Purpose
  ----------------------- ----------------------- -----------------------
  Identity                User, Address,          User identity, delivery
                          StoreMembership         addresses, and
                                                  store-level access

  Catalog                 Store, Category,        Store discovery,
                          Product, StoreProduct  product descriptions
                                                  and store-specific
                                                  listings

  Cart                    Cart, CartItem          Persistent customer
                                                  shopping carts

  Inventory               Inventory,              Current stock and
                          InventoryMovement       auditable stock changes

  Ordering                Order, OrderItem,       Orders, requested and
                          OrderStatusHistory      fulfilled items, and
                                                  lifecycle history

  Payments                Payment,                Simulated payment
                          PaymentTransaction      operations and
                                                  transaction history

  Delivery                Delivery                Simulated delivery
                                                  status

  Infrastructure          OutboxEvent             Reliable publication of
                                                  database-backed domain
                                                  events to Kafka
  -----------------------------------------------------------------------

### 5.1 Important domain concepts

-   **Product:** Global product description and measurement unit.
-   **StoreProduct:** A product offered by a specific store, with its
    own price and availability. Every price is USD, stored as an integer
    number of cents. There is no separate price type or currency field.
-   **Inventory:** Current stock for a store product.
-   **InventoryMovement:** An auditable record of stock changes.
-   **OrderItem:** Preserves the requested product and quantity, along
    with the fulfilled quantity of that same product.
-   **Payment:** Payment state and amount for an order.
-   **PaymentTransaction:** Individual capture or refund operations.
-   **OutboxEvent:** An event committed in the same database transaction
    as the business change it represents.

Order items preserve product and price snapshots so that later catalog
changes do not alter historical orders.

------------------------------------------------------------------------

## 6. Technical architecture

### 6.1 Architecture style

V1 uses a **modular monolith**: one Go codebase with clearly separated
business domains and application responsibilities.

The application has two entry points:

-   **API server:** Handles incoming HTTP requests.
-   **Background worker:** Handles asynchronous processing, Kafka
    consumers, outbox publishing, and background operations.

Both entry points share domain and infrastructure code. V1 does not
deploy independent microservices.

### 6.2 Technology stack

  -----------------------------------------------------------------------
  Technology                          Responsibility
  ----------------------------------- -----------------------------------
  Go                                  Application runtime and business
                                      logic

  Gin                                 HTTP routing and request handling

  PostgreSQL                          Primary persistent storage and
                                      source of truth

  pgx                                 PostgreSQL connectivity

  Goose                               Database schema migrations

  Redis                               Catalog caching, cart cache, and
                                      distributed coordination

  Kafka                               Asynchronous event communication

  Docker                              Application and infrastructure
                                      containerization

  Docker Compose                      Local development environment

  Environment variables and `.env`    Environment-specific configuration
  -----------------------------------------------------------------------

Gin is mandatory. The first in-memory application serves HTTP with the
Go standard library. After PostgreSQL persistence is in place, Gin
replaces that router and hosts the middleware in §6.3. Domain and
service code does not import the HTTP framework.

### 6.3 Middleware

The HTTP API will use centralized middleware for:

-   Request logging.
-   Request ID generation and propagation.
-   Panic recovery.
-   Authentication and authorization.
-   Request validation.
-   Rate limiting.
-   CORS.
-   Request timeout management.

### 6.4 Project layout

The repository will use
[golang-standards/project-layout](https://github.com/golang-standards/project-layout)
as its structural baseline. It is a community convention, not an
official Go language standard. Only directories that provide value to
the project need to be created.

Proposed top-level structure:

  Directory        Responsibility
  ---------------- ------------------------------------------------------
  `cmd/`           Application entry points, including API and worker
  `internal/`      Private application, domain, and infrastructure code
  `pkg/`           Reusable public libraries, only if needed
  `api/`           API specifications
  `configs/`       Configuration templates
  `deployments/`   Docker Compose and future deployment configurations
  `migrations/`    PostgreSQL migrations
  `scripts/`       Development and automation scripts
  `build/`         Build and CI configurations
  `test/`          Integration test infrastructure and test data
  `docs/`          Project documentation
  `tools/`         Development tools

Within `internal/`, the initial logical responsibilities are:

-   `app/`: application composition and lifecycle.
-   `domain/`: business entities and domain rules.
-   `service/`: application use cases.
-   `repository/`: persistence abstractions and implementations.
-   `handler/http`: HTTP endpoints. Handlers parse requests, check basic input shape, call services, and write responses.
-   `infrastructure/`: PostgreSQL, Redis, Kafka, and external
    integrations.
-   `middleware/`: HTTP middleware.

The structure is a starting point, not a requirement to create every
package before it is needed.

------------------------------------------------------------------------

## 7. Data management and infrastructure

### 7.1 PostgreSQL

PostgreSQL is the authoritative store for persistent business data.

It is responsible for:

-   Users, stores, catalog, and memberships.
-   Persistent shopping carts.
-   Orders and order history.
-   Inventory and inventory movements.
-   Payments and payment transactions.
-   Delivery records.
-   Outbox events.

The application relies on relational constraints and transactions to
protect data integrity.

### 7.2 Redis

Redis is used for:

-   Product and store catalog caching.
-   Shopping cart caching.
-   Cache expiration and invalidation.
-   Distributed coordination for selected background operations.

Redis is not the source of truth for persistent business data. Cached
data must be recoverable from PostgreSQL.

### 7.3 Distributed locking

The selected approach for distributed coordination is a Redis
lease-based lock.

Locks have a finite lifetime, use unique owner tokens, and can only be
released by their owner.

Intended use cases include coordinating singleton background tasks and
preventing multiple application instances from executing the same
non-critical scheduled operation simultaneously.

Redis distributed locks are **not** used to protect inventory or replace
PostgreSQL transactions and row-level locking. Database consistency
remains the responsibility of PostgreSQL.

The initial single-Redis-instance deployment does not claim the
fault-tolerance properties of a multi-master Redlock deployment.

### 7.4 Kafka and event processing

Kafka provides asynchronous communication between application
components.

Initial event domains include:

-   Orders.
-   Inventory.
-   Payments.
-   Delivery.
-   Notifications.

The system uses the **Transactional Outbox Pattern** to reliably publish
database-backed events.

Consumers must account for:

-   At-least-once delivery.
-   Idempotent processing.
-   Retry mechanisms.
-   Dead-letter handling.
-   Consumer group coordination.
-   Event ordering where required.

------------------------------------------------------------------------

## 8. Non-functional requirements

  -----------------------------------------------------------------------
  Category                            Requirement
  ----------------------------------- -----------------------------------
  Reliability                         Application components should
                                      recover gracefully from dependency
                                      failures

  Consistency                         Financial and inventory operations
                                      must be transactionally consistent

  Idempotency                         Retried requests and events must
                                      not duplicate business operations

  Concurrency                         Concurrent inventory operations
                                      must not cause overselling

  Security                            Password hashing, authentication,
                                      and authorization

  Performance                         Frequently accessed catalog data
                                      should be cached

  Observability                       Structured logging and request
                                      correlation

  Maintainability                     Clear separation of business
                                      domains

  Testability                         Unit, integration, and end-to-end
                                      testing
  -----------------------------------------------------------------------

------------------------------------------------------------------------

## 9. Future development --- V2

The following capabilities are explicitly outside V1.

  Area                  Planned capabilities
  --------------------- -------------------------------------------------------
  Microservices         Extract independent business services
  gRPC                  Synchronous inter-service communication
  Kafka                 Communication between independently deployed services
  Observability         Prometheus, Grafana, and OpenTelemetry
  Distributed tracing   Jaeger or Grafana Tempo
  Metrics               Application, infrastructure, and business metrics
  Deployment            Cloud or VPS deployment
  Orchestration         Kubernetes
  CI/CD                 Automated testing, building, and deployment
  Payments              Real payment provider integration
  Delivery              Real courier accounts and tracking

The V1 architecture should preserve clear domain boundaries so that
future extraction into services is possible, without introducing
microservice complexity prematurely.

------------------------------------------------------------------------

## 10. Explicitly out of scope for V1

-   Mobile or web frontend.
-   Real payment processing.
-   Real courier integrations.
-   Geographical delivery optimization.
-   Real-time GPS tracking.
-   Microservices.
-   gRPC.
-   Kubernetes.
-   Production cloud infrastructure.
-   Advanced product recommendation engine.

------------------------------------------------------------------------

## 11. Architectural decisions register

  -----------------------------------------------------------------------
  Decision                            Selected approach
  ----------------------------------- -----------------------------------
  Project layout                      golang-standards/project-layout

  Architecture                        Modular monolith

  HTTP framework                      Gin

  Database                            PostgreSQL

  Database driver                     pgx

  Migrations                          Goose

  Cache                               Redis

  Cart persistence                    PostgreSQL with Redis cache

  Distributed locks                   Redis lease-based locks for
                                      coordination

  Inventory concurrency               PostgreSQL transactions and
                                      row-level locking

  Message broker                      Kafka

  Event publishing                    Transactional outbox

  Communication                       HTTP within V1

  Background processing               Separate Go worker

  Local infrastructure                Docker Compose

  Configuration                       Environment variables and `.env`
  -----------------------------------------------------------------------

------------------------------------------------------------------------

## 12. Specification status and next steps

### Defined

-   Product purpose and user roles.
-   Functional requirements.
-   Core business workflows.
-   Order lifecycle.
-   Domain boundaries and main entities.
-   Technology stack.
-   High-level project layout.
-   Caching and distributed coordination responsibilities.
-   Event-driven architecture direction.
-   V1 and V2 boundaries.

### To be specified

-   Detailed product requirements and acceptance criteria.
-   Complete API contract.
-   Final PostgreSQL schema and migrations.
-   Detailed application component interactions.
-   Error handling and retry policies.
-   Test strategy.
-   Deployment and operational procedures.

### Recommended next steps

1.  Formalize the Product Requirements Document (PRD), including use
    cases and acceptance criteria.
2.  Finalize the Technical Architecture Document (TAD).
3.  Define the API contract.
4.  Validate the database schema against the finalized business rules.
5.  Establish the initial repository and local Docker Compose
    environment.
6.  Begin implementation with the application foundation.

**Guiding principle:** GroceryGo should be a realistic backend
engineering project. Every technology should solve a meaningful problem
in the product, and architectural complexity should be introduced only
when there is a concrete reason for it.
