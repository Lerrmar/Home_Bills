ALTER TABLE properties ADD COLUMN merged_into INTEGER REFERENCES properties(id);
CREATE TABLE property_aliases (
 address_key TEXT PRIMARY KEY,
 address TEXT NOT NULL,
 property_id INTEGER NOT NULL REFERENCES properties(id)
);
ALTER TABLE documents ADD COLUMN confirmation_source TEXT NOT NULL DEFAULT '';
UPDATE documents SET confirmation_source='manual' WHERE confirmed=1;
ALTER TABLE documents ADD COLUMN auto_status TEXT NOT NULL DEFAULT '';
ALTER TABLE documents ADD COLUMN detected_address TEXT NOT NULL DEFAULT '';
ALTER TABLE documents ADD COLUMN manual_link INTEGER NOT NULL DEFAULT 0 CHECK(manual_link IN (0,1));
UPDATE documents SET manual_link=1 WHERE property_id IS NOT NULL OR account_id IS NOT NULL OR confirmed=1 OR period<>'' OR amount IS NOT NULL OR accrued IS NOT NULL;
