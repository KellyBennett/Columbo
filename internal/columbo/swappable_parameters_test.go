package columbo

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func parameterListConfig() Config {
	c := quiet()
	c.Severity["long-parameter-list"] = "fail"
	return c
}

func TestLongParameterListNamesSameTypedParameters(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture("package fixture\ntype Money int\n\nfunc Transfer(from string,\n\tto string,\n\tamount Money,\n\tmemo []byte,\n\tat int64,\n) error {\n\treturn nil\n}\n")
	c := h.one(h.investigate(dir, parameterListConfig()), "long-parameter-list")
	require.Len(t, c.Failures, 1)
	f := c.Failures[0]
	require.Equal(t, "LC-4", f.Check)
	require.Equal(t, "Can `from` and `to`, both `string`, be passed in each other's place?", f.Ask)
	require.Equal(t, "func Transfer(from string, to string, amount Money, memo []byte, at int64) error", f.Quote)
	require.Equal(t, "Introduce Parameter Object, or a named type per role.", f.Cure)
	require.Equal(t, []any{"signature", "source.go", 4, 9}, []any{f.Source.Kind, f.Source.File, f.Source.StartLine, f.Source.EndLine})
}

func TestLongParameterListGivesOneFailurePerSameTypedGroup(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture("package fixture\nfunc Place(x, y, z int, name string, label string) {}\n")
	c := h.one(h.investigate(dir, parameterListConfig()), "long-parameter-list")
	asks := []string{}
	for _, f := range c.Failures {
		asks = append(asks, f.Ask)
		require.Equal(t, "func Place(x, y, z int, name string, label string)", f.Quote)
	}
	require.Equal(t, []string{
		"Can `x`, `y` and `z`, all `int`, be passed in each other's place?",
		"Can `name` and `label`, both `string`, be passed in each other's place?",
	}, asks)
}

func TestLongParameterListWithDistinctTypesHasNoFailure(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture("package fixture\ntype ID string\nfunc Distinct(a int, b string, c bool, d ID, e []byte) {}\n")
	c := h.one(h.investigate(dir, parameterListConfig()), "long-parameter-list")
	require.Empty(t, c.Failures)
}
