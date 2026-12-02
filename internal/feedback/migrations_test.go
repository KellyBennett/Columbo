package feedback

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/KellyBennett/Columbo/internal/feedbackdb"
	"github.com/stretchr/testify/require"
)

func runSQLiteProbe(t *testing.T, script string, args ...string) {
	t.Helper()
	command := exec.Command("python3", append([]string{"-c", "import sqlite3, sys\nfrom pathlib import Path\n" + script}, args...)...)
	output, err := command.CombinedOutput()
	require.NoError(t, err, string(output))
}

func historicalStore(t *testing.T, version int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "historical.sqlite")
	schema := filepath.Join("..", "feedbackdb", "fixtures", fmt.Sprintf("schema-v%d.sql", version))
	runSQLiteProbe(t, `
with sqlite3.connect(sys.argv[1]) as db:
    db.execute("PRAGMA foreign_keys=ON")
    db.executescript(Path(sys.argv[2]).read_text())
    db.execute("PRAGMA application_id=" + sys.argv[3])
    db.execute("PRAGMA user_version=" + sys.argv[4])
    db.executescript("""
INSERT INTO repositories(name,first_seen,last_seen)
VALUES ('o/r','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO pull_requests(id,repository,number,title,author,state,merged,created_at,first_seen,last_seen)
VALUES (7,'o/r',1,'Test','dev','open',0,'2026-01-01T00:00:00Z','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO comments(kind,id,pull_request_id,author,body,created_at,updated_at,case_id,role,state,rule,first_seen,last_seen)
VALUES ('issue',9,7,'bot','finding','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z','C-1','finding','open','long-function','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
INSERT INTO reactions(id,comment_kind,comment_id,author,content,created_at,first_seen,last_seen)
VALUES (11,'issue',9,'dev','+1','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z');
""")
    try:
        db.execute("UPDATE comments SET state='clearing' WHERE kind='issue' AND id=9")
    except sqlite3.IntegrityError as error:
        assert 'CHECK constraint failed' in str(error), error
    else:
        raise AssertionError("historical schema accepted clearing")
`, path, schema, fmt.Sprint(feedbackdb.SQLiteApplicationID), fmt.Sprint(version))
	return path
}

func createOrUpgradeStore(t *testing.T, path string) {
	t.Helper()
	store, err := feedbackdb.Open(path)
	require.NoError(t, err)
	require.NoError(t, store.Close())
}

func TestOpenUpgradesHistoricalFeedbackStores(t *testing.T) {
	fresh := filepath.Join(t.TempDir(), "fresh.sqlite")
	createOrUpgradeStore(t, fresh)
	for _, version := range []int{1, 2} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			path := historicalStore(t, version)
			createOrUpgradeStore(t, path)
			runSQLiteProbe(t, `
def schema(db):
    return {
        (kind, name): " ".join(ddl.replace('"comments"', 'comments').split())
        for kind, name, ddl in db.execute("SELECT type, name, sql FROM sqlite_schema WHERE sql IS NOT NULL")
    }

with sqlite3.connect(sys.argv[1]) as upgraded, sqlite3.connect(sys.argv[2]) as fresh:
    got, want = schema(upgraded), schema(fresh)
    assert got == want, (got.keys() ^ want.keys(), [key for key in got.keys() & want.keys() if got[key] != want[key]])
    assert upgraded.execute("PRAGMA user_version").fetchone() == (3,)
    assert not upgraded.execute("PRAGMA foreign_key_check").fetchall()
    assert upgraded.execute("SELECT comment_kind, comment_id, author, content FROM reactions WHERE id=11").fetchone() == ('issue', 9, 'dev', '+1')
    upgraded.execute("UPDATE comments SET state='clearing' WHERE kind='issue' AND id=9")
    assert upgraded.execute("SELECT state FROM comments WHERE kind='issue' AND id=9").fetchone() == ('clearing',)
`, path, fresh)
		})
	}
}

func TestOpenRollsBackRebuildWhenForeignKeysAreInvalid(t *testing.T) {
	path := historicalStore(t, 2)
	runSQLiteProbe(t, `
with sqlite3.connect(sys.argv[1]) as db:
    db.execute("PRAGMA foreign_keys=OFF")
    db.execute("UPDATE reactions SET comment_id=10 WHERE id=11")
`, path)
	store, err := feedbackdb.Open(path)
	require.ErrorContains(t, err, "migration found foreign key violations")
	require.Nil(t, store)

	runSQLiteProbe(t, `
with sqlite3.connect(sys.argv[1]) as db:
    assert db.execute("PRAGMA user_version").fetchone() == (2,)
    assert db.execute("SELECT comment_id FROM reactions WHERE id=11").fetchone() == (10,)
    assert db.execute("SELECT state FROM comments WHERE kind='issue' AND id=9").fetchone() == ('open',)
    try:
        db.execute("UPDATE comments SET state='clearing' WHERE kind='issue' AND id=9")
    except sqlite3.IntegrityError as error:
        assert 'CHECK constraint failed' in str(error), error
    else:
        raise AssertionError("rollback did not restore the historical constraint")
`, path)
}
