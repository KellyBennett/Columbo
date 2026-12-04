package columbo

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCaseCarriesFailuresInItsJSON(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture("package fixture\nfunc F(a int, b string, c bool, d float64, e byte) {}\n")
	report, err := Analyze(dir, []string{"./..."}, longParameterConfig())
	require.NoError(t, err)
	c := h.one(report, "long-parameter-list")
	empty, err := json.Marshal(c)
	require.NoError(t, err)
	require.Contains(t, string(empty), `"failures":[]`)
	want := Failure{Check: "LC-1", Ask: "Is the collaborator received rather than built?", Source: Source{Kind: "construction", File: "a.go", StartLine: 42, EndLine: 42}, Quote: "client := store.NewClient(cfg)", Cure: "Inject Dependency."}
	c.Failures = append(c.Failures, want)
	encoded, err := json.Marshal(c)
	require.NoError(t, err)
	var decoded struct {
		Failures []map[string]any `json:"failures"`
	}
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	require.Len(t, decoded.Failures, 1)
	got := decoded.Failures[0]
	require.Equal(t, []any{"LC-1", want.Ask, want.Quote, want.Cure}, []any{got["check"], got["ask"], got["quote"], got["cure"]})
	require.Equal(t, float64(42), got["source"].(map[string]any)["start_line"])
}

func TestMisfactoringLibraryStaysSmallAndSourced(t *testing.T) {
	for smell, entries := range misfactorings {
		require.Contains(t, smells, smell)
		require.LessOrEqual(t, len(entries), misfactoringLimit, smell)
		for _, entry := range entries {
			require.NotEmpty(t, entry.Avoid, smell)
			require.NotEmpty(t, entry.Sources, "%s: %s", smell, entry.Avoid)
		}
	}
}
func TestGuidanceAppendsMisfactoringsAfterCatalogAvoids(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(duplicateFixture("First"))
	h.write(dir, "second.go", duplicateFixture("Second"))
	report, err := Analyze(dir, []string{"./..."}, duplicateConfig())
	require.NoError(t, err)
	c := h.one(report, "duplicate-code")
	require.Equal(t, []string{
		"Extracting ordinary Go boilerplate or unrelated operations solely to remove a structural match.",
		"Treating structural similarity as semantic equivalence.",
		"Telling the copies apart with boolean flags.",
		"Merging the copies into a helper that takes two parameters of the same type.",
		"Replacing per-type methods with reflection over struct tags, which turns a schema rename into a silent miss instead of a compile error.",
	}, c.Avoid)
}
