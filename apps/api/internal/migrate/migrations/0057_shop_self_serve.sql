-- Approved shops open branches and give out coupons by themselves
-- (internal/httpapi/vendorbranches.go, vendorcoupons.go).

-- '' = the same hours as the shop.
ALTER TABLE branches ADD COLUMN IF NOT EXISTS hours text NOT NULL DEFAULT '';
-- Closed by the shop itself. Only then may the shop open it again: one closed
-- by SLUXPOP stays closed until SLUXPOP opens it.
ALTER TABLE branches ADD COLUMN IF NOT EXISTS paused_by_shop boolean NOT NULL DEFAULT false;

-- The same for a coupon the shop stopped giving out.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS shop_stopped boolean NOT NULL DEFAULT false;
-- Works at every branch of its shop: a branch opened later joins it.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS every_branch boolean NOT NULL DEFAULT false;
-- What the shop answered when making it, to change it or make another like it.
-- NULL = made by SLUXPOP.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS shop_answers jsonb;

-- The wide picture on top of the shop's page; '' = none. photo_url is its square one.
ALTER TABLE shop_applications ADD COLUMN IF NOT EXISTS cover_url text NOT NULL DEFAULT '';
