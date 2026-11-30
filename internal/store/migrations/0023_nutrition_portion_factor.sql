-- Portion scaling per account: NULL = the option is off (standard portions),
-- a value = on with that factor (0.25..5.0).
ALTER TABLE nutrition_settings ADD COLUMN portion_factor REAL;
