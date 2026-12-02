CREATE TABLE IF NOT EXISTS orders_demo (
    id BIGSERIAL PRIMARY KEY,
    status TEXT NOT NULL,
    amount INT NOT NULL
);
