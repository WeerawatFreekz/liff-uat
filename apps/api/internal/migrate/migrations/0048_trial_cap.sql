-- Trial cap: a shop on trial may hand out this many coupons in total, across
-- all its coupons. NULL = no cap (shops on a package, and the platform's own).
-- claims_taken counts every coupon the shop has handed out, for all shops,
-- so a cap set later starts from the true number.
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS claim_cap integer CHECK (claim_cap >= 0);
ALTER TABLE workspaces ADD COLUMN IF NOT EXISTS claims_taken integer NOT NULL DEFAULT 0;

UPDATE workspaces w SET claims_taken = (SELECT count(*) FROM claims c WHERE c.workspace_id = w.id AND c.status = 'granted');
