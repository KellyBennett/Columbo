package columbo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const familyHelpers = `package fixture

func sameString(name, a, b string, diffs []string) []string {
	if a != b {
		return append(diffs, name)
	}
	return diffs
}

func sameInt(name string, a, b int, diffs []string) []string {
	if a != b {
		return append(diffs, name)
	}
	return diffs
}

type UserRow struct {
	ID   string
	Name string
	Age  int
}

type OrderRow struct {
	Code  string
	Total int
}

type ItemRow struct {
	SKU   string
	Title string
	Count int
}

func (r UserRow) Diff(o UserRow) []string {
	diffs := sameString("id", r.ID, o.ID, nil)
	diffs = sameString("name", r.Name, o.Name, diffs)
	return sameInt("age", r.Age, o.Age, diffs)
}

func (r OrderRow) Diff(o OrderRow) []string {
	diffs := sameString("code", r.Code, o.Code, nil)
	return sameInt("total", r.Total, o.Total, diffs)
}
`

const thirdFamilyMember = `
func (r *ItemRow) Diff(o ItemRow) []string {
	diffs := sameString("sku", r.SKU, o.SKU, nil)
	diffs = sameString("title", r.Title, o.Title, diffs)
	return sameInt("count", r.Count, o.Count, diffs)
}
`

func TestMethodFamilyIsOneDuplicateCase(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(familyHelpers + thirdFamilyMember)
	r := h.investigate(dir, duplicateConfig())
	c := h.one(r, "duplicate-code")
	require.Equal(t, []string{"source.go: func (r UserRow) Diff(o UserRow) []string {", "source.go: func (r OrderRow) Diff(o OrderRow) []string {", "source.go: func (r *ItemRow) Diff(o ItemRow) []string {"}, failureQuotes(c))
	for _, f := range c.Failures {
		require.Equal(t, []string{repetitionCheck, repetitionAsk, methodFamilyCure}, []string{f.Check, f.Ask, f.Cure})
	}
	require.Equal(t, 3, h.clueValue(c, "method-family-members"))
	require.NotContains(t, c.Avoid, boilerplateAvoid)
	require.Contains(t, c.Avoid, "Replacing per-type methods with reflection over struct tags, which turns a schema rename into a silent miss instead of a compile error.")
	h.snapshot(r)
}

func TestMethodsCallingDifferentHelpersAreNoFamily(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(familyHelpers + strings.ReplaceAll(thirdFamilyMember, `return sameInt("count", r.Count, o.Count, diffs)`, `return diffs`))
	require.Empty(t, h.investigate(dir, duplicateConfig()).Cases)
}

func TestTwoMethodsAreNoFamily(t *testing.T) {
	h := &testHarness{T: t}
	require.Empty(t, h.investigate(h.fixture(familyHelpers), duplicateConfig()).Cases)
}

func TestMethodsWithDifferentSignaturesAreNoFamily(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(familyHelpers + strings.ReplaceAll(thirdFamilyMember, "Diff(o ItemRow) []string", "Diff(o ItemRow, extra int) []string"))
	require.Empty(t, h.investigate(dir, duplicateConfig()).Cases)
}

func TestMethodFamiliesDistinguishVariadicSignatures(t *testing.T) {
	for _, scenario := range []struct {
		name, thirdParameter string
		want                 int
	}{
		{"same-slice-signatures", "[]string", 1},
		{"variadic-third-method", "...string", 0},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			h := &testHarness{T: t}
			source := "package fixture\nfunc count(values []string) int { return len(values) }\n" +
				"type First struct{}\ntype Second struct{}\ntype Third struct{}\n" +
				"func (First) Count(values []string) int { return count(values) }\n" +
				"func (Second) Count(values []string) int { return count(values) }\n" +
				"func (Third) Count(values " + scenario.thirdParameter + ") int { return count(values) }\n"
			config := duplicateConfig()
			config.Counts["duplicate-tokens"] = 10000
			report, err := Analyze(h.fixture(source), []string{"./..."}, config)
			require.NoError(t, err)
			require.Len(t, report.Cases, scenario.want)
		})
	}
}
