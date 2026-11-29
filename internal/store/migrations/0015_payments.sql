CREATE TABLE payment (
    id TEXT PRIMARY KEY,
    household_id TEXT NOT NULL REFERENCES household(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    direction TEXT NOT NULL CHECK (direction IN ('out', 'in')),
    amount_cents INTEGER NOT NULL CHECK (amount_cents >= 1 AND amount_cents <= 100000000),
    category TEXT NOT NULL DEFAULT 'other' CHECK (category IN ('housing', 'utilities', 'subscriptions', 'transport', 'health', 'insurance', 'other')),
    due_date TEXT,
    recur_interval INTEGER CHECK (recur_interval > 0),
    recur_unit TEXT CHECK (recur_unit IN ('month', 'year')),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'skipped')),
    paid_on TEXT,
    paid_by TEXT REFERENCES app_user(id) ON DELETE SET NULL,
    notes TEXT NOT NULL DEFAULT '',
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    created_by TEXT,
    CHECK ((recur_interval IS NULL AND recur_unit IS NULL) OR (recur_interval IS NOT NULL AND recur_unit IS NOT NULL))
);

CREATE INDEX idx_payment_household_status_due ON payment (household_id, status, due_date);

CREATE INDEX idx_payment_household_paid_on ON payment (household_id, paid_on)
