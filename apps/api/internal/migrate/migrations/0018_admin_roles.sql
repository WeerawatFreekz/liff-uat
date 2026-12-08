-- Admin accounts managed from the console.

-- owner: also adds people, changes roles and resets sign-ins. operator:
-- everything else. Accounts made before roles existed could do everything.
ALTER TABLE admin_users ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT 'owner'
    CHECK (role IN ('owner', 'operator'));
ALTER TABLE admin_users ALTER COLUMN role SET DEFAULT 'operator';

-- full: the link sets a new password and authenticator. mfa: it asks for the
-- password the person has and only replaces the authenticator, so the link
-- alone does not open the account.
ALTER TABLE admin_setup_tokens ADD COLUMN IF NOT EXISTS kind text NOT NULL DEFAULT 'full'
    CHECK (kind IN ('full', 'mfa'));
