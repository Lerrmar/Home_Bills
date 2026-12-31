CREATE TABLE payments (
 id INTEGER PRIMARY KEY,
 document_id INTEGER NOT NULL REFERENCES documents(id) ON DELETE RESTRICT,
 account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,
 period TEXT NOT NULL CHECK(length(period)=7),
 amount INTEGER NOT NULL CHECK(amount>0 AND amount<=999999999999),
 paid_on TEXT NOT NULL CHECK(length(paid_on)=10),
 reference TEXT NOT NULL DEFAULT '',
 note TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL,
 voided_at TEXT NOT NULL DEFAULT '',
 void_reason TEXT NOT NULL DEFAULT ''
);
CREATE INDEX payments_account_period_idx ON payments(account_id,period);
CREATE UNIQUE INDEX payments_reference_idx ON payments(account_id,reference) WHERE reference<>'' AND voided_at='';
CREATE TABLE payment_receipts (
 payment_id INTEGER PRIMARY KEY REFERENCES payments(id) ON DELETE RESTRICT,
 original_name TEXT NOT NULL,
 mime TEXT NOT NULL CHECK(mime IN ('application/pdf','image/png','image/jpeg')),
 sha256 TEXT NOT NULL CHECK(length(sha256)=64),
 size INTEGER NOT NULL CHECK(size>0 AND size<=26214400),
 content BLOB NOT NULL CHECK(length(content)=size)
);
CREATE INDEX payment_receipts_sha_idx ON payment_receipts(sha256);
