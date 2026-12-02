-- name: CreateOrder :one
INSERT INTO orders_demo (status, amount)
VALUES ($1, $2)
RETURNING id, status, amount;

-- name: GetOrder :one
SELECT id, status, amount
FROM orders_demo
WHERE id = $1;

-- name: ListOrdersByStatus :many
SELECT id, status, amount
FROM orders_demo
WHERE status = $1
ORDER BY id
LIMIT $2;

-- name: UpdateOrderStatus :exec
UPDATE orders_demo
SET status = $2
WHERE id = $1;
