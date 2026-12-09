-- Customer care from the console: find a customer, see their coupons, and
-- block, reset or delete them. See internal/httpapi/customers.go.

-- Blocked: LINE sign-in is refused and live sessions end. Deleted: the
-- personal data is wiped (the row stays so coupon counts and shop history
-- add up); the same LINE account signing in again starts a new customer.
ALTER TABLE users ADD COLUMN IF NOT EXISTS blocked_at timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS deleted_at timestamptz;

-- A customer's history in the audit log.
CREATE INDEX IF NOT EXISTS admin_audit_target_idx ON admin_audit (target, created_at DESC);
