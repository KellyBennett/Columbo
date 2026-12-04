package columbo

import (
	"testing"

	"github.com/stretchr/testify/require"
)

const catalogEntries = `{"alpha", "Alpha"},
  {"beta", "Beta"},
  {"gamma", "Gamma"},
  {"delta", "Delta"},
  {"epsilon", "Epsilon"},
  {"zeta", "Zeta"},
  {"eta", "Eta"},
  {"theta", "Theta"},
  {"iota", "Iota"},
  {"kappa", "Kappa"},
  {"lambda", "Lambda"},`

func TestLongFunctionSkipsOneLiteralCatalog(t *testing.T) {
	prelude := "package fixture\ntype Rule struct{ ID, Title string }\n"
	for _, x := range []struct {
		name, body string
		want       []string
	}{
		{"returned-literal-passes", "return []Rule{\n  " + catalogEntries + "\n }", []string{}},
		{"appended-in-loop-fails", "var rules []Rule\n for _, pair := range [][2]string{\n  " + catalogEntries + "\n } {\n  rules = append(rules, Rule{pair[0], pair[1]})\n }\n return rules", []string{"long-function fixture.Catalog"}},
	} {
		t.Run(x.name, func(raw *testing.T) {
			h := &testHarness{T: raw}
			source := prelude + "func Catalog() []Rule {\n " + x.body + "\n}\n"
			require.ElementsMatch(raw, x.want, smellsOf(h.investigate(h.fixture(source), scopeConfig("long-function"))))
		})
	}
}
