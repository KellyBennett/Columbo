package feedbackdb

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const SchemaVersion = 3

const SQLiteApplicationID = 'C'<<24 | 'L'<<16 | 'M'<<8 | 'F'

//go:embed schema.sql
var sqliteSchema string

type Store struct {
	db      *sql.DB
	queries Querier
}

func Open(path string) (*Store, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	db, err := openDatabase(path)
	if err != nil {
		return nil, err
	}
	if err = prepare(db, path); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db: db, queries: New(db)}, nil
}

func openDatabase(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	uri := &url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: url.Values{"_pragma": {"foreign_keys(1)"}}.Encode()}
	db, err := sql.Open("sqlite", uri.String())
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

func prepare(db *sql.DB, path string) error {
	var applicationID, userVersion, objects int
	if err := db.QueryRow("SELECT (SELECT application_id FROM pragma_application_id), (SELECT user_version FROM pragma_user_version), (SELECT count(*) FROM sqlite_schema)").Scan(&applicationID, &userVersion, &objects); err != nil {
		return err
	}
	switch {
	case applicationID == 0 && userVersion == 0 && objects == 0:
		return create(db)
	case applicationID != SQLiteApplicationID:
		return fmt.Errorf("%s is not a Columbo feedback store", path)
	case userVersion == 1:
		if err := migrateV1(db); err != nil {
			return err
		}
		return migrateV2(db)
	case userVersion == 2:
		return migrateV2(db)
	case userVersion != SchemaVersion:
		return fmt.Errorf("%s has feedback store schema version %d; this build reads version %d", path, userVersion, SchemaVersion)
	}
	return nil
}

func migrateV1(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.Exec(`CREATE TABLE observations (
 id TEXT PRIMARY KEY,
 repository TEXT NOT NULL REFERENCES repositories(name),
 number INTEGER NOT NULL CHECK (number > 0),
 observed_at TEXT NOT NULL,
 payload TEXT NOT NULL CHECK (json_valid(payload))
) STRICT;
CREATE INDEX observations_pull ON observations(repository, number, observed_at);
PRAGMA user_version=2;`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func migrateV2(db *sql.DB) (err error) {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer func() {
		_, restoreErr := conn.ExecContext(ctx, "PRAGMA foreign_keys=ON")
		err = errors.Join(err, restoreErr)
	}()

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = rebuildComments(tx); err != nil {
		return err
	}
	var violations bool
	if err = tx.QueryRow("SELECT EXISTS (SELECT 1 FROM pragma_foreign_key_check)").Scan(&violations); err != nil {
		return err
	}
	if violations {
		return errors.New("feedback store migration found foreign key violations")
	}
	if _, err = tx.Exec("PRAGMA user_version=3"); err != nil {
		return err
	}
	return tx.Commit()
}

func rebuildComments(tx *sql.Tx) error {
	table, indexes := commentDDL()
	if table == "" {
		return errors.New("comments table missing from embedded feedback schema")
	}
	const columns = "kind, id, pull_request_id, author, body, path, line, commit_id, in_reply_to, created_at, updated_at, case_id, role, state, rule, first_seen, last_seen"
	steps := []string{
		table,
		"INSERT INTO comments_v3 (" + columns + ") SELECT " + columns + " FROM comments",
		"DROP TABLE comments",
		"ALTER TABLE comments_v3 RENAME TO comments",
	}
	for _, statement := range append(steps, indexes...) {
		if _, err := tx.Exec(statement); err != nil {
			return err
		}
	}
	return nil
}

func commentDDL() (table string, indexes []string) {
	for part := range strings.SplitSeq(sqliteSchema, ";") {
		statement := strings.TrimSpace(part)
		switch {
		case strings.HasPrefix(statement, "CREATE TABLE comments ("):
			table = strings.Replace(statement, "CREATE TABLE comments (", "CREATE TABLE comments_v3 (", 1)
		case strings.HasPrefix(statement, "CREATE INDEX ") && strings.Contains(statement, " ON comments("):
			indexes = append(indexes, statement)
		}
	}
	return table, indexes
}

func create(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(sqliteSchema); err != nil {
		return err
	}
	if _, err = tx.Exec(fmt.Sprintf("PRAGMA application_id=%d; PRAGMA user_version=%d", SQLiteApplicationID, SchemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Queries() Querier { return s.queries }

func (s *Store) Update(ctx context.Context, fn func(Querier) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(New(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }
