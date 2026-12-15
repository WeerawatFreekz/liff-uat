-- Roles: a role is a named set of permissions (internal/perm). A Super Admin
-- edits them; code asks only for permissions. door says whose roles they are:
-- 'admin' now, 'shop' (Owner Admin, Branch) with shop accounts.
CREATE TABLE roles (
    id          text PRIMARY KEY CHECK (id ~ '^[a-z][a-z0-9_]{1,31}$'),
    door        text NOT NULL CHECK (door IN ('admin', 'shop')),
    name        text NOT NULL CHECK (length(name) BETWEEN 1 AND 60),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 300),
    permissions text[] NOT NULL DEFAULT '{}',
    builtin     boolean NOT NULL DEFAULT false,   -- cannot be deleted
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- The two roles that existed, with exactly what each could do.
-- owner: every permission, always (not stored; see perm.ForRole).
INSERT INTO roles (id, door, name, description, permissions, builtin) VALUES
  ('owner', 'admin', 'Super Admin', 'ทำได้ทุกอย่าง รวมถึงจัดการผู้ใช้งานและ Role', '{}', true),
  ('operator', 'admin', 'Admin Operation', 'งานประจำวันทั้งหมด ยกเว้นผู้ใช้งาน การเข้าสู่ระบบ หยุดรับสิทธิ์ โดเมนลิงก์ และลบบัญชีลูกค้า',
   ARRAY['campaigns.view', 'campaigns.edit', 'claims.view', 'claims.redeem', 'shops.view', 'shops.edit', 'shops.approve',
         'customers.view', 'customers.phone', 'customers.manage', 'reports.manage',
         'home.edit', 'search.edit', 'content.edit', 'screens.manage', 'system.view'], true);

ALTER TABLE admin_users DROP CONSTRAINT IF EXISTS admin_users_role_check;
ALTER TABLE admin_users ADD CONSTRAINT admin_users_role_fkey FOREIGN KEY (role) REFERENCES roles (id);

GRANT SELECT, INSERT, UPDATE, DELETE ON roles TO app_user;
