CREATE TABLE folder_watch (
    id INTEGER PRIMARY KEY CHECK(id=1),
    folder TEXT NOT NULL DEFAULT '',
    enabled INTEGER NOT NULL DEFAULT 0 CHECK(enabled IN (0,1))
);
INSERT INTO folder_watch(id) VALUES(1);

-- Tombstones retain only the content hash when an archived document is deleted.
-- An explicit manual import remains possible.
CREATE TABLE folder_seen (
    sha256 TEXT PRIMARY KEY CHECK(length(sha256)=64),
    document_id INTEGER REFERENCES documents(id) ON DELETE SET NULL
);
CREATE INDEX folder_seen_document_idx ON folder_seen(document_id);
