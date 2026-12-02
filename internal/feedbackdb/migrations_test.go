package feedbackdb

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func historicalStore(t *testing.T, version int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "historical.sqlite")
	db, err := openDatabase(path)
	require.NoError(t, err)
	defer db.Close()
	schema, err := os.ReadFile(fmt.Sprintf("testdata/schema-v%d.sql", version))
	require.NoError(t, err)
	_, err = db.Exec(string(schema))
	require.NoError(t, err)
	_, err = db.Exec(fmt.Sprintf("PRAGMA application_id=%d; PRAGMA user_version=%d", SQLiteApplicationID, version))
	require.NoError(t, err)
	_, err = db.Exec(`
INSERT INTO repositories(name,first_seen,last_seen)
VALUES ('o/r','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO pull_requests(id,repository,number,title,author,state,merged,created_at,first_seen,last_seen)
VALUES (7,'o/r',1,'Test','dev','open',0,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO comments(kind,id,pull_request_id,author,body,created_at,updated_at,case_id,role,state,rule,first_seen,last_seen)
VALUES ('issue',9,7,'bot','finding','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z','C-1','finding','open','long-function','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO reactions(id,comment_kind,comment_id,author,content,created_at,first_seen,last_seen)
VALUES (11,'issue',9,'dev','+1','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');`)
	require.NoError(t, err)
	_, err = db.Exec("UPDATE comments SET state='clearing' WHERE kind='issue' AND id=9")
	require.ErrorContains(t, err, "CHECK constraint failed")
	return path
}

func schemaObjects(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	rows, err := db.Query("SELECT type || ':' || name, sql FROM sqlite_schema WHERE sql IS NOT NULL")
	require.NoError(t, err)
	defer rows.Close()
	objects := map[string]string{}
	for rows.Next() {
		var key, ddl string
		require.NoError(t, rows.Scan(&key, &ddl))
		objects[key] = strings.Join(strings.Fields(strings.ReplaceAll(ddl, `"comments"`, "comments")), " ")
	}
	require.NoError(t, rows.Err())
	return objects
}

func TestOpenUpgradesHistoricalFeedbackStores(t *testing.T) {
	fresh, err := Open(filepath.Join(t.TempDir(), "fresh.sqlite"))
	require.NoError(t, err)
	defer fresh.Close()
	wantSchema := schemaObjects(t, fresh.db)
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			path := historicalStore(t, version)
			store, err := Open(path)
			require.NoError(t, err)
			defer store.Close()
			require.Equal(t, wantSchema, schemaObjects(t, store.db))

			var actualVersion, violations, enabled int
			require.NoError(t, store.db.QueryRow("SELECT (SELECT user_version FROM pragma_user_version), (SELECT count(*) FROM pragma_foreign_key_check), (SELECT foreign_keys FROM pragma_foreign_keys)").Scan(&actualVersion, &violations, &enabled))
			require.Equal(t, SchemaVersion, actualVersion)
			require.Zero(t, violations)
			require.Equal(t, 1, enabled)

			var kind, author, content string
			var id int
			require.NoError(t, store.db.QueryRow("SELECT comment_kind, comment_id, author, content FROM reactions WHERE id=11").Scan(&kind, &id, &author, &content))
			require.Equal(t, "issue", kind)
			require.Equal(t, 9, id)
			require.Equal(t, "dev", author)
			require.Equal(t, "+1", content)
			_, err = store.db.Exec("UPDATE comments SET state='clearing' WHERE kind='issue' AND id=9")
			require.NoError(t, err)
			var state string
			require.NoError(t, store.db.QueryRow("SELECT state FROM comments WHERE kind='issue' AND id=9").Scan(&state))
			require.Equal(t, "clearing", state)
		})
	}
}

func TestOpenRollsBackRebuildWhenForeignKeysAreInvalid(t *testing.T) {
	path := historicalStore(t, 2)
	db, err := openDatabase(path)
	require.NoError(t, err)
	_, err = db.Exec("PRAGMA foreign_keys=OFF; UPDATE reactions SET comment_id=10 WHERE id=11")
	require.NoError(t, err)
	require.NoError(t, db.Close())

	store, err := Open(path)
	require.ErrorContains(t, err, "migration found foreign key violations")
	require.Nil(t, store)

	db, err = openDatabase(path)
	require.NoError(t, err)
	defer db.Close()
	var version, id int
	require.NoError(t, db.QueryRow("PRAGMA user_version").Scan(&version))
	require.Equal(t, 2, version)
	require.NoError(t, db.QueryRow("SELECT comment_id FROM reactions WHERE id=11").Scan(&id))
	require.Equal(t, 10, id)
	_, err = db.Exec("UPDATE comments SET state='clearing' WHERE kind='issue' AND id=9")
	require.ErrorContains(t, err, "CHECK constraint failed")
}
