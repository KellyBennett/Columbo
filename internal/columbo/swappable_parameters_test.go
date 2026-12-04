package columbo

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func parameterListConfig() Config {
	c := quiet()
	c.Severity["long-parameter-list"] = "fail"
	return c
}

func TestMultilineParameterFailuresCanBeSaved(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture("package fixture\nfunc Transfer(a, b struct {\n Value int\n}, c bool, d string, e []byte) {}\n")
	report, err := Analyze(dir, []string{"./..."}, parameterListConfig())
	require.NoError(t, err)
	finding := h.one(report, "long-parameter-list")
	require.Len(t, finding.Failures, 1)
	require.Equal(t, "a struct { Value int }, b struct { Value int }", finding.Failures[0].Quote)
	path := filepath.Join(t.TempDir(), "report.sqlite")
	require.NoError(t, WriteSnapshot(path, report, "test"))
	snapshot, err := OpenSnapshot(path)
	require.NoError(t, err)
	require.NoError(t, snapshot.Close())
}

func TestLongParameterListNamesSameTypedParameters(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture("package fixture\ntype Money int\n\nfunc Transfer(from string,\n\tto string,\n\tamount Money,\n\tmemo []byte,\n\tat int64,\n) error {\n\treturn nil\n}\n")
	c := h.one(h.investigate(dir, parameterListConfig()), "long-parameter-list")
	require.Len(t, c.Failures, 1)
	f := c.Failures[0]
	require.Equal(t, "LC-4", f.Check)
	require.Equal(t, "Can two arguments of the same type be passed in each other's place?", f.Ask)
	require.Equal(t, "from string, to string", f.Quote)
	require.Equal(t, "Introduce Parameter Object, or a named type per role.", f.Cure)
	require.Equal(t, []any{"signature", "source.go", 4, 9}, []any{f.Source.Kind, f.Source.File, f.Source.StartLine, f.Source.EndLine})
}

func TestLongParameterListGivesOneFailurePerSameTypedGroup(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture("package fixture\nfunc Place(x, y, z int, name string, label string) {}\n")
	c := h.one(h.investigate(dir, parameterListConfig()), "long-parameter-list")
	quotes := []string{}
	for _, f := range c.Failures {
		quotes = append(quotes, f.Quote)
	}
	require.Equal(t, []string{"x int, y int, z int", "name string, label string"}, quotes)
}

func TestLongParameterListWithDistinctTypesHasNoFailure(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture("package fixture\ntype ID string\nfunc Distinct(a int, b string, c bool, d ID, e []byte) {}\n")
	c := h.one(h.investigate(dir, parameterListConfig()), "long-parameter-list")
	require.Empty(t, c.Failures)
}
