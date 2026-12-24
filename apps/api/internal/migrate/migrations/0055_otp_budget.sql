-- The ceilings on OTP codes set in Admin. No row = the values in .env
-- (OTP_PER_HOUR, OTP_PER_DAY, OTP_PER_MONTH). One row at most.
CREATE TABLE IF NOT EXISTS otp_budget (
    one        boolean PRIMARY KEY DEFAULT true CHECK (one),
    per_hour   integer NOT NULL CHECK (per_hour > 0),
    per_day    integer NOT NULL CHECK (per_day > 0),
    per_month  integer NOT NULL CHECK (per_month > 0),
    changed_by text NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT now()
);
GRANT SELECT, INSERT, UPDATE ON otp_budget TO app_user;
