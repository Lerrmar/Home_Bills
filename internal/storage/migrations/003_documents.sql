CREATE TABLE documents (
    id INTEGER PRIMARY KEY,
    sha256 TEXT NOT NULL UNIQUE CHECK(length(sha256)=64),
    original_name TEXT NOT NULL,
    size INTEGER NOT NULL CHECK(size > 0 AND size <= 26214400),
    imported_at TEXT NOT NULL,
    source TEXT NOT NULL CHECK(source IN ('manual')),
    property_id INTEGER REFERENCES properties(id) ON DELETE RESTRICT,
    account_id INTEGER REFERENCES accounts(id) ON DELETE RESTRICT,
    period TEXT NOT NULL DEFAULT '',
    active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
    CHECK(account_id IS NULL OR property_id IS NULL)
);
CREATE TABLE document_blobs (
    document_id INTEGER PRIMARY KEY REFERENCES documents(id) ON DELETE RESTRICT,
    content BLOB NOT NULL CHECK(length(content)>0 AND length(content)<=26214400)
);
CREATE INDEX documents_account_idx ON documents(account_id);
CREATE INDEX documents_property_idx ON documents(property_id);
