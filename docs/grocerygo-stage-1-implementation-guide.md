# GroceryGo Stage 1: Step-by-Step Guide

Stage 1 builds a small Go API that can take an order from browsing to delivery. It uses sample data stored in memory, so restarting the app clears changes. Do not add PostgreSQL, Gin, Redis, Kafka, Docker, real login, or real payment and delivery services during this stage. Serve HTTP with the Go standard library. Gin is required in Stage 3, after PostgreSQL.

## Steps

### 1. Create the Go application

Create `go.mod` and `cmd/api/main.go`. Make the program start an HTTP server on `:8080`, or on the address set by `HTTP_ADDR`.

**Check:** `go run ./cmd/api` starts the server.

### 2. Add a health endpoint

Add `GET /healthz` in `internal/handler/http`. Put later endpoints in that package too. `cmd/api` calls `internal/app` to register the handlers and run the server. The health endpoint should return a small success response when the server is running. Set a shutdown handler so Ctrl+C stops the server cleanly.

**Check:** `curl http://localhost:8080/healthz` returns success.

### 3. Add sample stores and products

Create Go types for stores, categories, products, and stock. Add sample data for at least two active stores and one inactive store. Include products with different prices by store and one product with no stock.

Every price is USD. Store it as an `int64` number of cents on the store's product listing. Do not add a `Price` struct or a currency field. Do not use floating-point numbers for money.

**Check:** The sample data demonstrates store-specific prices, inactive stores, and unavailable products.

### 4. Let customers browse

Add endpoints to list active stores, view one store, and list that store's categories and products. Product results should show the current store price and whether the product is available. Add a simple name search if time allows.

**Check:** Inactive stores and products from other stores do not appear in results.

### 5. Add an in-memory cart

Create a cart for a customer and a single store. Add endpoints to view the cart, add a product, change its quantity, and remove it. Reject zero or negative quantities and products that do not belong to the cart's store.

For this stage, use a clearly named development customer instead of building login.

**Check:** The cart contains only products from its selected store and shows their current prices.

### 6. Check out the cart

Add an endpoint to turn the cart into an order. Before creating the order, check that the store and products are still active and read their current prices again. Reject an empty cart.

Copy each product's name, unit, quantity, and price into the order. The order must keep these values even if the sample catalog later changes. Calculate the total from these copied prices, not from a total sent by the client.

**Check:** A catalog price change does not change an order that was already created.

### 7. Record order status changes

Give each order a status and a list of status changes. Start an order as `PLACED`. Add one function that checks whether a requested status change is allowed; use it whenever an order changes status.

Use this normal path:

```text
PLACED → STORE_PROCESSING → CONFIRMED → AWAITING_PAYMENT
       → READY_FOR_DELIVERY → OUT_FOR_DELIVERY → DELIVERED
```

Also support `CANCELLED` and `PAYMENT_FAILED`. Reject status changes that are not allowed, and record who made each change when known.

**Check:** An order cannot move from `DELIVERED` back to `READY_FOR_DELIVERY`.

### 8. Let a store employee process an order

Add an endpoint to start processing an order. For this stage, use a sample employee identity. Check that the order belongs to the employee's store and is still `PLACED`.

**Check:** An employee cannot process an order from another store or process a completed order again.

### 9. Fulfill what is in stock

For each requested product, fulfill as many units as are currently in stock, up to the requested amount. Reduce stock by that amount. Record the fulfilled quantity. Do not replace an unavailable product with another one.

Recalculate the order total using only fulfilled quantities. Update stock, order items, total, and status together. Protect this operation with a mutex so two requests cannot spend the same stock. Make sure a repeated request does not reduce stock twice.

**Check:** If the customer requests five units and only three are in stock, the order shows five requested and three fulfilled, and stock becomes zero.

### 10. Simulate payment

Add an endpoint that records a successful or failed payment for the order total. Make the outcome selectable in development so both cases are easy to try. Keep payment status separate from order status: a failed payment is not the same as a cancelled order.

If you add capture and refunds now, record each operation and reject refunds above the captured amount.

**Check:** You can inspect a successful payment and a failed payment without changing the order into the wrong state.

### 11. Update delivery status

Add endpoints to view and update delivery status. Use a sample operator identity. Allow delivery to start only after the order is fulfilled and paid. Record each status change.

**Check:** An unpaid order cannot be marked as out for delivery; a delivered order stays delivered.

### 12. Add consistent HTTP errors

Return a JSON error with a short code and message. Use `400` for invalid input, `404` for missing records, and `409` for a request that conflicts with the current order or cart state. Do not return internal error details to the caller.

**Check:** Invalid quantities, missing IDs, and invalid status changes return useful errors instead of crashing the server.

### 13. Write run instructions and API examples

Document how to start the server, which sample IDs and development identities to use, and how to complete the flow. Include example requests for browsing, adding to cart, checkout, fulfillment, payment, and delivery. State clearly that data resets when the process restarts.

**Check:** Someone else can follow the instructions without changing the source code.

## Suggested order for trying the API

1. Start the server and call `/healthz`.
2. List stores and products; choose an active store.
3. Create a cart and add one or more products.
4. Check out and save the returned order ID.
5. Start processing and fulfill the order as the sample employee.
6. Record a successful payment as the sample customer.
7. Advance delivery as the sample operator until it is delivered.
8. Repeat with a product that has limited or zero stock, then try a failed payment.

Use the route names and JSON fields implemented by the project consistently in the API examples. Choose simple, consistent paths before writing the examples and keep them stable while implementing the stage.

## Stage 1 is complete when

- The server starts locally and responds to the health check.
- A customer can browse products, create a cart, and check out.
- A store employee can fulfill all or part of an order without making stock negative or substituting products.
- Payment success and failure can be demonstrated.
- An operator can update delivery through to `DELIVERED`.
- Invalid requests return errors and do not leave data half changed.
- The run instructions explain that data is temporary and show the whole flow.

After this, add PostgreSQL in Stage 2 so data survives restarts. Gin is required in Stage 3, after PostgreSQL.
