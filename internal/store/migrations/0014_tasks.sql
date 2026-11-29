-- Tabela zadań domowych (Etap 3: Zadania i obowiązki).
-- Izolacja gospodarstw przez household_id, a recurrence_interval i recurrence_unit
-- muszą być ustawione razem albo oba NULL.
CREATE TABLE task (
    id TEXT PRIMARY KEY,
    household_id TEXT NOT NULL REFERENCES household(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    assignee_id TEXT REFERENCES app_user(id) ON DELETE SET NULL,
    due_date TEXT,
    priority TEXT NOT NULL DEFAULT 'normal' CHECK (priority IN ('low', 'normal', 'high')),
    category TEXT NOT NULL DEFAULT 'other' CHECK (category IN ('chores', 'paperwork', 'maintenance', 'shopping', 'other')),
    recurrence_interval INTEGER CHECK (recurrence_interval IS NULL OR recurrence_interval > 0),
    recurrence_unit TEXT CHECK (recurrence_unit IS NULL OR recurrence_unit IN ('day', 'week', 'month')),
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'cancelled')),
    done_at BIGINT,
    done_by TEXT,
    created_at BIGINT NOT NULL,
    updated_at BIGINT NOT NULL,
    created_by TEXT,
    CHECK ((recurrence_interval IS NULL) = (recurrence_unit IS NULL))
);

CREATE INDEX idx_task_household_status_due ON task (household_id, status, due_date);

CREATE INDEX idx_task_household_assignee ON task (household_id, assignee_id);
