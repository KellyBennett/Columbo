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

	_ "modernc.org/sqlite"
)

const SchemaVersion = 3

const SQLiteApplicationID = 'C'<<24 | 'L'<<16 | 'M'<<8 | 'F'

//go:embed schema.sql
var sqliteSchema string

//go:embed migration-v2.sql
var migrationV2 string

//go:embed migration-v3.sql
var migrationV3 string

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
	case userVersion < 1 || userVersion > SchemaVersion:
		return fmt.Errorf("%s has feedback store schema version %d; this build reads version %d", path, userVersion, SchemaVersion)
	}
	return upgrade(db, userVersion)
}

func upgrade(db *sql.DB, version int) error {
	if version == 1 {
		if err := migrateV1(db); err != nil {
			return err
		}
		version = 2
	}
	if version == 2 {
		return migrateV2(db)
	}
	return nil
}

func migrateV1(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(migrationV2); err != nil {
		return err
	}
	return tx.Commit()
}

func migrateV2(db *sql.DB) error {
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return rebuildComments(ctx, conn)
}

func rebuildComments(ctx context.Context, conn *sql.Conn) (err error) {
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
	if _, err = tx.ExecContext(ctx, migrationV3); err != nil {
		return err
	}
	if err = checkForeignKeys(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func checkForeignKeys(ctx context.Context, tx *sql.Tx) error {
	var violations bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM pragma_foreign_key_check)").Scan(&violations); err != nil {
		return err
	}
	if violations {
		return errors.New("feedback store migration found foreign key violations")
	}
	return nil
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
