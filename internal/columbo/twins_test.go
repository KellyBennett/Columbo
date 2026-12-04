package columbo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const twinParams = `package fixture

type Params struct {
	ID, Name, Email, Status, Note string
}

func save(Params) {}

func Insert(id, name, email string) {
	save(Params{
		ID:     id,
		Name:   name,
		Email:  email,
		Status: "new",
	})
}
`

func TestTwinLiteralsAreOneDuplicateCase(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(twinParams)
	h.write(dir, "update.go", "package fixture\n\nfunc Update(email, id, name string) {\n\tp := Params{Status: \"changed\", Email: email, ID: id, Name: name}\n\tsave(p)\n}\n")
	r := h.investigate(dir, duplicateConfig())
	c := h.one(r, "duplicate-code")
	require.Equal(t, "fixture.Insert", c.Symbol)
	require.Equal(t, []string{"source.go: save(Params{", "update.go: p := Params{Status: \"changed\", Email: email, ID: id, Name: name}"}, failureQuotes(c))
	for _, f := range c.Failures {
		require.Equal(t, []string{repetitionCheck, repetitionAsk, twinLiteralCure}, []string{f.Check, f.Ask, f.Cure})
	}
	require.Equal(t, 4, h.clueValue(c, "twin-literal-keys"))
	require.Equal(t, 2, h.clueValue(c, "duplicate-fragments"))
	require.Equal(t, canonical(r), canonical(h.investigate(dir, duplicateConfig())))
	h.snapshot(r)
}

func TestLiteralsWithDifferentKeysOrTooFewAreNotTwins(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(twinParams)
	h.write(dir, "update.go", "package fixture\n\nfunc Update(email, id, name string) {\n\tsave(Params{Note: \"changed\", Email: email, ID: id, Name: name})\n\tsave(Params{Email: email, ID: id, Name: name})\n\tsave(Params{Email: email, ID: id, Name: name})\n}\n")
	require.Empty(t, h.investigate(dir, duplicateConfig()).Cases)
}

func TestTwinLiteralsInDifferentPackagesAreNotTwins(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(twinParams)
	require.NoError(t, os.Mkdir(filepath.Join(dir, "other"), 0700))
	h.write(dir, "other/update.go", "package other\n\nimport \"fixture\"\n\nfunc Update(email, id, name string) fixture.Params {\n\treturn fixture.Params{Status: \"changed\", Email: email, ID: id, Name: name}\n}\n")
	require.Empty(t, h.investigate(dir, duplicateConfig()).Cases)
}

const coveredTwin = `
func NAME(id, name, email string) int {
	p := Params{ID: id, Name: name, Email: email, Status: "new"}
	total := len(p.ID) + len(p.Name)
	for _, r := range p.Email {
		if r == '@' {
			total += 2
		} else {
			total--
		}
	}
	save(p)
	return total
}
`

func TestTwinLiteralsInsideDuplicateCopiesAddNoCase(t *testing.T) {
	h := &testHarness{T: t}
	dir := h.fixture(twinParams[:strings.Index(twinParams, "func Insert")] + strings.ReplaceAll(coveredTwin, "NAME", "First"))
	h.write(dir, "second.go", "package fixture\n"+strings.ReplaceAll(coveredTwin, "NAME", "Second"))
	c := h.one(h.investigate(dir, duplicateConfig()), "duplicate-code")
	require.Equal(t, extractFunction, c.Failures[0].Cure)
}
