CREATE TABLE observations (
 id TEXT PRIMARY KEY,
 repository TEXT NOT NULL REFERENCES repositories(name),
 number INTEGER NOT NULL CHECK (number > 0),
 observed_at TEXT NOT NULL,
 payload TEXT NOT NULL CHECK (json_valid(payload))
) STRICT;
CREATE INDEX observations_pull ON observations(repository, number, observed_at);
PRAGMA user_version=2;
