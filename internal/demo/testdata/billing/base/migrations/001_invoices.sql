CREATE TABLE invoices (
    id       BIGSERIAL PRIMARY KEY,
    customer TEXT NOT NULL,
    total    NUMERIC(12, 2) NOT NULL,
    sent_at  TIMESTAMPTZ
);
