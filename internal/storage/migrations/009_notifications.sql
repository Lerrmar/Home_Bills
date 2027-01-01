ALTER TABLE folder_watch ADD COLUMN interval_seconds INTEGER NOT NULL DEFAULT 60 CHECK(interval_seconds IN (30,60,300,900));
CREATE TABLE reminder_rules (
 account_id INTEGER PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
 expected_day INTEGER NOT NULL CHECK(expected_day BETWEEN 0 AND 31),
 payment_day INTEGER NOT NULL CHECK(payment_day BETWEEN 0 AND 31),
 lead_days INTEGER NOT NULL CHECK(lead_days BETWEEN 0 AND 14),
 start_period TEXT NOT NULL
);
CREATE TABLE notifications (
 key TEXT PRIMARY KEY,
 kind TEXT NOT NULL CHECK(kind IN ('new','review','missing','due')),
 account_id INTEGER REFERENCES accounts(id) ON DELETE CASCADE,
 period TEXT NOT NULL DEFAULT '',
 detail TEXT NOT NULL,
 created_at TEXT NOT NULL,
 read_at TEXT NOT NULL DEFAULT '',
 resolved_at TEXT NOT NULL DEFAULT ''
);
-- Existing documents are not announced as new on migration. A new hash is
-- announced once, atomically with its PDF, regardless of import source.
CREATE TRIGGER notify_document_import AFTER INSERT ON documents BEGIN
 INSERT OR IGNORE INTO notifications(key,kind,detail,created_at)
 VALUES('new:'||NEW.sha256,'new',NEW.original_name,NEW.imported_at);
END;
