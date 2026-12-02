CREATE TABLE comments_v3 (
 kind TEXT NOT NULL CHECK (kind IN ('review', 'issue')),
 id INTEGER NOT NULL CHECK (id > 0),
 pull_request_id INTEGER NOT NULL REFERENCES pull_requests(id) ON DELETE CASCADE,
 author TEXT NOT NULL CHECK (length(author) > 0),
 body TEXT NOT NULL,
 path TEXT,
 line INTEGER CHECK (line > 0),
 commit_id TEXT,
 in_reply_to INTEGER CHECK (in_reply_to > 0),
 created_at TEXT NOT NULL CHECK (created_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
 updated_at TEXT NOT NULL CHECK (updated_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
 case_id TEXT CHECK (length(case_id) > 0),
 role TEXT CHECK (length(role) > 0),
 state TEXT CHECK (state IN ('open', 'clearing', 'cleared')),
 rule TEXT CHECK (length(rule) > 0),
 first_seen TEXT NOT NULL CHECK (first_seen GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
 last_seen TEXT NOT NULL CHECK (last_seen GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'),
 PRIMARY KEY (kind, id),
 CHECK ((case_id IS NULL) = (role IS NULL) AND (role IS NULL) = (state IS NULL)),
 CHECK (rule IS NULL OR case_id IS NOT NULL),
 CHECK (kind = 'review' OR (path IS NULL AND line IS NULL AND commit_id IS NULL AND in_reply_to IS NULL))
) STRICT;
INSERT INTO comments_v3 (kind, id, pull_request_id, author, body, path, line, commit_id, in_reply_to, created_at, updated_at, case_id, role, state, rule, first_seen, last_seen)
SELECT kind, id, pull_request_id, author, body, path, line, commit_id, in_reply_to, created_at, updated_at, case_id, role, state, rule, first_seen, last_seen FROM comments;
DROP TABLE comments;
ALTER TABLE comments_v3 RENAME TO comments;
CREATE INDEX comments_pull_request ON comments(pull_request_id);
CREATE INDEX comments_rule ON comments(role, rule);
PRAGMA user_version=3;
