-- How pressing "รับสิทธิ์" works for a campaign:
--   queue   : the press joins the campaign's Redis queue and the worker hands
--             out seats in queue order (built for big drops: thousands at once)
--   instant : the API hands out the seat inside the same request, so the
--             person sees the result right away (for campaigns without a rush)
-- Locked once anyone has pressed, like the seats and the opening time.
ALTER TABLE campaigns ADD COLUMN IF NOT EXISTS claim_mode text NOT NULL DEFAULT 'queue'
    CHECK (claim_mode IN ('queue', 'instant'));
