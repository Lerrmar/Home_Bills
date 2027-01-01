CREATE TABLE meter_documents (
    document_id INTEGER PRIMARY KEY REFERENCES documents(id) ON DELETE CASCADE,
    readings TEXT NOT NULL CHECK(json_valid(readings) AND json_type(readings)='array' AND length(readings)<=65536)
);
