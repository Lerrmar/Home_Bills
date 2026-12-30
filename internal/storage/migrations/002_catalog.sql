CREATE TABLE properties (
    id INTEGER PRIMARY KEY,
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    address TEXT NOT NULL DEFAULT '',
    area REAL CHECK (area IS NULL OR area > 0),
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1))
);
CREATE TABLE providers (
    id INTEGER PRIMARY KEY,
    code TEXT UNIQUE,
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    name_key TEXT NOT NULL UNIQUE,
    website TEXT NOT NULL DEFAULT '',
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1))
);
INSERT INTO providers(code,name,name_key,website) VALUES
 ('residentid','Resident ID','resident id','https://my.residentid.ru'),
 ('epd47','ЕИРЦ ЛО','еирц ло','https://lk.epd47.ru'),
 ('rtk','РТК СПб','ртк спб','https://lk.rtk.spb.ru'),
 ('rks','РКС-энерго','ркс-энерго','https://lk.rks-energo.ru');
CREATE TABLE accounts (
    id INTEGER PRIMARY KEY,
    property_id INTEGER NOT NULL REFERENCES properties(id) ON DELETE RESTRICT,
    provider_id INTEGER NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
    external_account_number TEXT NOT NULL CHECK (length(trim(external_account_number)) > 0),
    namespace TEXT NOT NULL DEFAULT '',
    namespace_key TEXT NOT NULL DEFAULT '',
    label TEXT NOT NULL DEFAULT '',
    active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1)),
    UNIQUE(provider_id, namespace_key, external_account_number)
);
CREATE INDEX accounts_property_idx ON accounts(property_id);
