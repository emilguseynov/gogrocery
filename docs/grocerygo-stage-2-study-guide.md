# GroceryGo Stage 2: PostgreSQL Study Guide

Stage 2 replaces the in-memory repositories with PostgreSQL so that business data survives a restart and inventory stays correct under concurrent requests. Each step lists the work to do in this project. The SQL, the Go code, and the design choices are yours.

## Ground rules

- **The HTTP contract does not change.** Paths, JSON fields, and status codes stay as they are in Stage 1. The README examples and the existing handler tests keep passing.
- **Business rules stay where they are.** The domain and service packages decide what is allowed. SQL lives only in repository or infrastructure code.
- **PostgreSQL becomes the source of truth.** You may keep the in-memory adapters for fast unit tests, but the normal application runs on PostgreSQL.
- **Stay inside the stage.** Do not add Gin, Redis, Kafka, real authentication, or idempotency keys yet. The development customer, employee, and operator remain; they just become database rows. Gin is required in Stage 3, after this stage.
- **Persist only what Stage 1 uses.** Stage 1 has no address type and no delivery record. Delivery is an order status changed by the operator. So Stage 2 has no `addresses` table and no `delivery_records` table. Add them in the stage that introduces those features.
- **Track progress.** Each step maps to an item in [`docs/progress.md`](progress.md).

| Guide steps | Progress item |
| --- | --- |
| 1–3 | 9. Schema and migrations |
| 4–8 | 10. PostgreSQL repositories |
| 9 | 11. Transactional fulfillment |
| 8, 10–11 | 12. Persist carts and orders |

---

## Step 1. Design the schema

The tables are: users, stores, memberships, categories, products, store products, carts, cart items, inventory, inventory movements, orders, order items, order status history, payments, and payment transactions. Write down each one with its columns, primary key, foreign keys, unique rules, checks, and indexes, and the Go domain type it maps to. Resolve these points from the current code:

- **Listings and stock.** `domain.StoreOffer` combines a store's price and its current quantity. The specification stores store products and inventory separately. Decide how the repository combines them again when it reads.
- **Development identities.** Customer 1, employee 2 at store 1, and operator 3 are constants in `internal/domain/identity.go`. If other tables reference users, these must exist as rows. Decide how roles and store memberships are stored, leaving room for Stage 4 authentication.
- **Status history actor.** `OrderStatusChange.Actor` is a string today. Decide what the column holds and whether it references a user.
- **Active cart.** Find how Stage 1 decides that a cart is active and what happens to it at checkout. Make "one active cart per customer and store" a rule the database enforces.
- **Order items.** They keep name, unit, price, requested quantity, and fulfilled quantity. Fulfilled quantity is at most the requested quantity, and both are non-negative. The shortfall is requested minus fulfilled once the order has been confirmed. Do not store that shortfall.
- **Inventory movements.** Each row should answer why the stock changed, by how much, when, and for which order.
- **Payments.** Decide how many payments an order can have and how capture and refund transactions are stored.
- **Delivery.** Stage 1 tracks delivery only through order status and its history, with the operator as the actor. That needs no extra table.
- **No addresses, no substitutions.** There is no address table, no address column on orders, no substitution table, and no replacement-product column.
Every rule in the Stage 1 checks should end up either as a database constraint or as a deliberate Go-only rule.

---

## Step 2. Write Goose migrations

- Create a `migrations/` directory and split the schema into these files, in dependency order:

```
migrations/
  00001_identity.sql
  00002_catalog.sql
  00003_inventory.sql
  00004_carts.sql
  00005_orders.sql
  00006_payments.sql
```

| File | Tables | Depends on |
| --- | --- | --- |
| `00001_identity.sql` | users, stores, memberships | nothing outside this file |
| `00002_catalog.sql` | categories, products, store_products | stores from 00001 |
| `00003_inventory.sql` | inventory | store_products from 00002 |
| `00004_carts.sql` | carts, cart_items | users, stores, products |
| `00005_orders.sql` | orders, order_items, order_status_history, inventory_movements | users, stores, products, inventory |
| `00006_payments.sql` | payments, payment_transactions | orders |
- Give every migration a working down section.
- Decide whether the application applies migrations at startup or you run them as a separate command.
- On an empty database, run a full up, a full down, and another full up without manual fixes.

---

## Step 3. Seed the Stage 1 sample data

- Match `NewSampleCatalog` in `internal/repository/memory/catalog.go` exactly. It defines three stores including one inactive store, two categories, three products, store-specific prices, and one product with zero stock.
- Add the development users and the employee's store membership.
- Choose the seed mechanism, such as a separate seed directory, a SQL script, or a small Go command.
- Make the seed safe to run twice, and make sure newly inserted rows get IDs that do not collide with the seeded ones.

---

## Step 4. Connect Go to PostgreSQL

- Read the database URL from the environment and document it in a `.env.example`.
- Create a `pgxpool` pool at startup with a timeout, and exit with a readable error when the database is unreachable.
- Close the pool after the HTTP server has finished shutting down.
- Keep the password out of logs.

---

## Step 5. Prepare the repository interfaces

The interfaces live in `internal/repository/` with implementations in `memory/` and `postgres/`. `CatalogRepository` already takes a `context.Context` and distinguishes missing records from database errors. The cart, order, and payment interfaces still need context support.

- Do this as its own refactor, with no SQL yet.
- Add a context and error returns wherever a database call could need them, and pass them through services and handlers from the request context.
- Make sure an unexpected repository error reaches the client as a `500` without internal details.
- Update the in-memory adapters and tests to match. `go test ./...` passes and no HTTP response changes.
- Keep the server and `cmd/api/readme_test.go` on the same route definitions in `internal/app/router.go`.

---

## Step 6. Build a database test harness

- Write a helper that gives a test a connected pool with migrations applied and data reset.
- Write one set of behavior tests per repository that runs against both the in-memory and the PostgreSQL adapter.
- Decide what `go test ./...` does on a machine without a database, and document it in the README.
- The database tests pass in any order, with `-count=2`, and with `-race`.

---

## Step 7. Catalog repository

- Implement the catalog reads behind the interface from Step 5.
- Combine store products and inventory into the offer values the service expects.
- Decide whether the name search runs in SQL or stays in the service, and escape `%` and `_` from user input if it runs in SQL.
- Check whether any Stage 1 behavior or test relied on slice order, and add explicit ordering where it did.
- Save the Stage 1 browse responses before you switch, and confirm the new ones are identical.

---

## Step 8. Cart, order, and payment repositories

- Implement the cart repository. Creating a cart returns the database-assigned ID. Saving a cart and its items is atomic.
- Two concurrent requests to open a cart for the same customer and store end with one cart. The database constraint decides, and the service returns the existing cart.
- Implement the order repository. Items keep their snapshot values, and status history is only inserted, never rewritten, and keeps its order.
- Implement payments with their transactions. The delivery service keeps using the order repository.
- `Payment.Pay` in `internal/service/payment.go` creates the payment and then saves the order as two separate writes. Checkout has the same two-write shape. Choose a pattern for transactions that span repositories and make both operations atomic.
- Add a test that forces the second write to fail and shows the first write was rolled back.

---

## Step 9. Transactional fulfillment

`Cart.Fulfill` in `internal/service/order.go` holds a `sync.Mutex`, reads stock, and then writes new stock through `Catalog.Deduct`. That is safe in one process only. Rebuild it as one transaction:

1. Lock the order and check its status inside the transaction.
2. Lock the inventory rows the order needs, in a consistent order.
3. Recheck stock against the requested quantities.
4. Deduct only the fulfilled quantities.
5. Write the inventory movements.
6. Update the fulfilled quantities, the total, the status, and the status history.
7. Commit everything together.

Place the transaction boundary consistently with the pattern from Step 8, and decide whether the mutex stays. A repeated request gets the same HTTP response it gets in Stage 1.

Write concurrency tests that start many goroutines at once:

- Several orders compete for the same limited stock. Stock never goes negative, and the movement records add up to the change in stock.
- The same order is fulfilled many times concurrently. Stock is deducted exactly once.
- The tests pass repeatedly with `-race` and a high `-count`.

---

## Step 10. Make PostgreSQL the default

- Add a Compose file under `deployments/` that starts PostgreSQL for local development.
- Wire the PostgreSQL repositories in the application entry point. Decide whether an in-memory mode remains, and if it does, how it is selected.
- Update the README: start the database, apply migrations, seed it, run the application, and reset everything. Drop the statement that data resets on restart for the normal mode.
- Keep `cmd/api/readme_test.go` passing.

---

## Step 11. Prove the stage is done

- **A restart does not lose business data.** Run the full README flow, restart the application, and read the cart, order, payment, and delivery status. Repeat by restarting the PostgreSQL container without deleting its volume.
- **The HTTP contract is unchanged.** The handler tests and the README test pass without edits to their expectations.
- **Updates stay consistent under concurrency.** The Step 9 tests pass repeatedly with `-race`.

Then check the Stage 2 items in `docs/progress.md` and move the **Now:** line to Stage 3.
