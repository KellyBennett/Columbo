package columbo

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuiltInIOTypesAreReportedThroughParameters(t *testing.T) {
	for _, x := range []struct {
		path, name string
		want       bool
	}{
		{"database/sql", "DB", true}, {"database/sql", "NullString", false},
		{"net/http", "Client", true}, {"net/http", "Request", false},
		{"os", "File", true}, {"github.com/jackc/pgx/v5", "Conn", true},
		{"github.com/jackc/pgx/v5/pgxpool", "Pool", true},
		{"github.com/jackc/pgx/v5/pgtype", "Text", false}, {"example.com/pgx", "Conn", false},
	} {
		t.Run(x.path+"."+x.name, func(t *testing.T) {
			h := &testHarness{T: t}
			dir := h.fixture(fmt.Sprintf("package fixture\nimport p %q\nfunc F(value *p.%s) {}\n", x.path, x.name))
			if strings.Contains(x.path, ".") {
				version := "v0.0.0"
				if strings.HasSuffix(x.path, "/v5") {
					version = "v5.0.0"
				}
				inspectionSQLWriteFile(t, dir, "types/go.mod", "module "+x.path+"\n\ngo 1.25.1\n")
				inspectionSQLWriteFile(t, dir, "types/types.go", "package p\ntype "+x.name+" struct{}\n")
				h.write(dir, "go.mod", fmt.Sprintf("module fixture\n\ngo 1.25.1\nrequire %s %s\nreplace %s => ./types\n", x.path, version, x.path))
			}
			report, err := Analyze(dir, []string{"./..."}, dependencyChecksConfig())
			require.NoError(t, err)
			if !x.want {
				require.Empty(t, report.Cases)
				return
			}
			finding := h.one(report, dependencySmell)
			require.Equal(t, "LC-2", finding.Failures[0].Check)
			require.Equal(t, "value *p."+x.name, finding.Failures[0].Quote)
		})
	}
}

const storePackage = `package store
import "database/sql"
type Store struct{ db *sql.DB }
func (s *Store) Close() error { return s.db.Close() }
type Row struct{ ID string }
`
const servicePackage = `package service
type Service struct{ name string }
func (s *Service) Name() string { return s.name }
`
const adapterConsumers = `package consumer
import ("fixture/store"; "fixture/service")
func Store(s *store.Store) error { return s.Close() }
func Row(r store.Row) string { return r.ID }
func Service(s *service.Service) string { return s.Name() }
`

func TestAdapterPackagesAreInferredFromImportedIOFields(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.module(map[string]string{"store/store.go": storePackage, "service/service.go": servicePackage, "consumer/consumer.go": adapterConsumers})
	for _, pattern := range []string{"./...", "./consumer"} {
		report, err := Analyze(dir, []string{pattern}, dependencyChecksConfig())
		require.NoError(t, err)
		finding := h.one(report, dependencySmell)
		require.Equal(t, "fixture/consumer.Store", finding.Symbol)
		require.Equal(t, "LC-2", finding.Failures[0].Check)
	}
}

func TestConfiguredAdapterPackagesReplaceInference(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.module(map[string]string{"store/store.go": storePackage, "service/service.go": servicePackage, "consumer/consumer.go": adapterConsumers})
	config := dependencyChecksConfig()
	config.Adapters = []string{"fixture/serv*"}
	report, err := Analyze(dir, []string{"./consumer"}, config)
	require.NoError(t, err)
	finding := h.one(report, dependencySmell)
	require.Equal(t, "fixture/consumer.Service", finding.Symbol)
	require.Equal(t, "LC-2", finding.Failures[0].Check)
	config.Adapters = []string{}
	report, err = Analyze(dir, []string{"./consumer"}, config)
	require.NoError(t, err)
	require.Empty(t, report.Cases, "an explicit empty list disables adapter inference")
}

func TestAdapterPackagesConfiguration(t *testing.T) {
	for _, x := range []struct {
		data, err string
		want      []string
	}{
		{"adapter-packages: [\"**/store\", \"example.com/db/*\"]\n", "", []string{"**/store", "example.com/db/*"}},
		{"adapter-packages: []\n", "", []string{}},
		{"adapter-packages: store\n", "adapter-packages must be a sequence", nil},
		{"adapter-packages: [\"[\"]\n", "invalid adapter package glob", nil},
	} {
		dir := t.TempDir()
		(&testHarness{T: t}).write(dir, ".columbo.yml", x.data)
		config, err := LoadConfig(filepath.Join(dir, ".columbo.yml"), true)
		if x.err != "" {
			require.ErrorContains(t, err, x.err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, x.want, config.Adapters)
	}
	require.Nil(t, Defaults().Adapters, "no key means infer")
}
