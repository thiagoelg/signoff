-- The nightly job reads only the invoices that were not sent yet.
CREATE INDEX CONCURRENTLY invoices_unsent ON invoices (id) WHERE sent_at IS NULL;
