ALTER TABLE documents ADD COLUMN qr_json TEXT NOT NULL DEFAULT '{"status":"pending","codes":[],"warnings":[]}';
