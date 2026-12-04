package columbo

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCaseCarriesFailuresInItsJSON(t *testing.T) {
	c := emptyCase()
	require.Contains(t, canonical(c), `"failures":[]`)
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
	for _, smell := range smells {
		c := emptyCase()
		c.Smell = smell
		guidance(c)
		want := append([]string{}, adviceCatalog[smell].avoid...)
		for _, entry := range misfactorings[smell] {
			want = append(want, entry.Avoid)
		}
		require.Equal(t, want, c.Avoid, smell)
	}
	c := emptyCase()
	c.Smell = "duplicate-code"
	guidance(c)
	require.Equal(t, "Telling the copies apart with boolean flags.", c.Avoid[len(adviceCatalog["duplicate-code"].avoid)])
}
