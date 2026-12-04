package columbo

import (
	"go/token"
	"go/types"
	"testing"

	"github.com/stretchr/testify/require"
)

func namedIn(path, name string) *types.Named {
	pkg := types.NewPackage(path, "p")
	return types.NewNamed(types.NewTypeName(token.NoPos, pkg, name, nil), types.NewStruct(nil, nil), nil)
}

func TestBuiltInIOTypesAreATable(t *testing.T) {
	for _, x := range []struct {
		path, name string
		want       bool
	}{
		{"database/sql", "DB", true},
		{"database/sql", "NullString", false},
		{"net/http", "Client", true},
		{"net/http", "Request", false},
		{"os", "File", true},
		{"github.com/jackc/pgx/v5", "Conn", true},
		{"github.com/jackc/pgx/v5/pgxpool", "Pool", true},
		{"github.com/jackc/pgx/v5/pgtype", "Text", false},
		{"example.com/pgx", "Conn", false},
	} {
		require.Equal(t, x.want, builtInIOType(types.NewPointer(namedIn(x.path, x.name))), "%s.%s", x.path, x.name)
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

func (h *testHarness) adapterEngine(adapters []string) *engine {
	dir := h.module(map[string]string{"store/store.go": storePackage, "service/service.go": servicePackage})
	config := quiet()
	config.Adapters = adapters
	engine, err := load(dir, []string{"./..."}, config)
	require.NoError(h.T, err)
	return engine
}

func packageType(e *engine, path, name string) types.Type {
	for _, f := range e.files {
		if f.packagePath() == path {
			return f.pkg.Types.Scope().Lookup(name).Type()
		}
	}
	return nil
}

func TestAdapterPackagesAreInferredFromBuiltInIOFields(t *testing.T) {
	h := &testHarness{T: t}
	e := h.adapterEngine(nil)
	require.True(t, e.adapters.contains("fixture/store"))
	require.False(t, e.adapters.contains("fixture/service"))
	require.True(t, e.adapters.concreteIOType(types.NewPointer(packageType(e, "fixture/store", "Store"))), "a type with methods declared in an adapter is I/O")
	require.False(t, e.adapters.ioType(packageType(e, "fixture/store", "Row")), "a method-less record declared in an adapter is data")
	require.False(t, e.adapters.ioType(packageType(e, "fixture/service", "Service")))
}

func TestConfiguredAdapterPackagesReplaceInference(t *testing.T) {
	h := &testHarness{T: t}
	e := h.adapterEngine([]string{"fixture/serv*"})
	require.False(t, e.adapters.contains("fixture/store"))
	require.True(t, e.adapters.contains("fixture/service"))
	require.True(t, e.adapters.ioType(packageType(e, "fixture/service", "Service")))
	require.False(t, e.adapters.ioType(packageType(e, "fixture/store", "Store")))
	require.False(t, h.adapterEngine([]string{}).adapters.contains("fixture/store"), "an empty list declares no adapters")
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
		config, err := decodeConfig([]byte(x.data), Defaults())
		if x.err != "" {
			require.ErrorContains(t, err, x.err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, x.want, config.Adapters)
	}
	require.Nil(t, Defaults().Adapters, "no key means infer")
}
