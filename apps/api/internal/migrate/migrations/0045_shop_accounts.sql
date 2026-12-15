-- Shop accounts: the people of a shop sign in with their own customer account
-- (phone + OTP) on the shop back-office website; a membership gives them a
-- shop role. Owner Admin runs the whole shop; Branch works the counter of the
-- branches they are given.

INSERT INTO roles (id, door, name, description, permissions, builtin) VALUES
  ('shop_owner', 'shop', 'Owner Admin', 'ดูแลทั้งร้าน ทุกสาขา และทีม', '{}', true),
  ('shop_branch', 'shop', 'Branch', 'พนักงานหน้าร้าน เห็นเฉพาะสาขาที่ได้รับมอบหมาย',
   ARRAY['shop.overview', 'shop.coupons', 'shop.redeem'], true);

-- The old names: owner and admin ran the shop, staff the counter.
ALTER TABLE memberships DROP CONSTRAINT IF EXISTS memberships_role_check;
UPDATE memberships SET role = CASE role WHEN 'staff' THEN 'shop_branch' ELSE 'shop_owner' END;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_fkey FOREIGN KEY (role) REFERENCES roles (id);
ALTER TABLE memberships ADD COLUMN IF NOT EXISTS invited_by uuid REFERENCES users (id) ON DELETE SET NULL;

-- The branches a member works at (Branch role). Owner Admin needs none.
CREATE TABLE member_branches (
    workspace_id uuid NOT NULL,
    user_id      uuid NOT NULL,
    branch_id    uuid NOT NULL REFERENCES branches (id) ON DELETE CASCADE,
    PRIMARY KEY (workspace_id, user_id, branch_id),
    FOREIGN KEY (workspace_id, user_id) REFERENCES memberships (workspace_id, user_id) ON DELETE CASCADE
);
CREATE INDEX member_branches_branch_idx ON member_branches (branch_id);

-- An invitation: a one-time link (and QR) an Owner Admin gives a new member.
-- Only the token's hash is kept.
CREATE TABLE shop_invites (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    role         text NOT NULL REFERENCES roles (id),
    branch_ids   uuid[] NOT NULL DEFAULT '{}',
    token_hash   bytea NOT NULL UNIQUE,
    note         text NOT NULL DEFAULT '' CHECK (length(note) <= 60),  -- who it is for, as the owner wrote it
    created_by   uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    used_by      uuid REFERENCES users (id) ON DELETE SET NULL,
    used_at      timestamptz,
    revoked_at   timestamptz
);
CREATE INDEX shop_invites_ws_idx ON shop_invites (workspace_id, created_at DESC);

GRANT SELECT, INSERT, UPDATE, DELETE ON memberships, member_branches, shop_invites TO app_user;
