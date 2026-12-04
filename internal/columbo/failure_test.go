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
