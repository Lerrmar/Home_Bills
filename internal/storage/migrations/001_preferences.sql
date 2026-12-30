CREATE TABLE preferences (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    theme TEXT NOT NULL CHECK (theme IN ('system', 'light', 'dark')),
    period TEXT NOT NULL DEFAULT ''
);
INSERT INTO preferences(id, theme, period) VALUES (1, 'system', '');
