package feedbackdb

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
)

//go:embed migration-v2.sql
var migrationV2 string

//go:embed migration-v3.sql
var migrationV3 string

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
