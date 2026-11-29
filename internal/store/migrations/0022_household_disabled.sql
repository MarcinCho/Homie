ALTER TABLE household ADD COLUMN disabled INT NOT NULL DEFAULT 0 CHECK (disabled IN (0, 1))
