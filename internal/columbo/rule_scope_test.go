package columbo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func (t *testHarness) module(files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	t.write(dir, "go.mod", "module fixture\n\ngo 1.25.1\n")
	for path, content := range files {
		require.NoError(t.T, os.MkdirAll(filepath.Join(dir, filepath.Dir(path)), 0700))
		t.write(dir, path, content)
	}
	return dir
}

func scopeConfig(smells ...string) Config {
	c := quiet()
	for _, smell := range smells {
		c.Severity[smell] = "fail"
	}
	return c
}

const longWiring = `func Wire(a, b, c, d, e int) {
 println(a)
 println(b)
 println(c)
 println(d)
 println(e)
 println(a)
 println(b)
 println(c)
 println(d)
 println(e)
 println(a)
}
`

func TestCompositionRootSkipsMetricRules(t *testing.T) {
	config := scopeConfig("long-function", "long-parameter-list")
	for _, x := range []struct {
		name, path, pkg string
		want            []string
	}{
		{"library-package-fails", "lib/wire.go", "lib", []string{"long-function fixture/lib.Wire", "long-parameter-list fixture/lib.Wire"}},
		{"main-package-passes", "tool/main.go", "main", []string{}},
		{"cmd-segment-passes", "cmd/tool/wiring/wire.go", "wiring", []string{}},
		{"cmd-substring-fails", "cmdline/wire.go", "cmdline", []string{"long-function fixture/cmdline.Wire", "long-parameter-list fixture/cmdline.Wire"}},
	} {
		t.Run(x.name, func(raw *testing.T) {
			h := &testHarness{T: raw}
			dir := h.module(map[string]string{x.path: "package " + x.pkg + "\n" + longWiring})
			require.ElementsMatch(raw, x.want, smellsOf(h.investigate(dir, config)))
		})
	}
}

func TestCompositionRootKeepsProseCommentsAndDuplicates(t *testing.T) {
	h := &testHarness{T: t}
	main := "package main\n\n// Wire everything up before serving.\nfunc main() {}\n" + strings.ReplaceAll(duplicateFunction, "NAME", "First") + strings.ReplaceAll(duplicateFunction, "NAME", "Second")
	dir := h.module(map[string]string{"cmd/tool/main.go": main})
	r := h.investigate(dir, scopeConfig(commentSmell, duplicateSmell, "long-function"))
	require.ElementsMatch(t, []string{"prose-comment fixture/cmd/tool.<package-clause>", "duplicate-code fixture/cmd/tool.First"}, smellsOf(r))
}

func TestCompositionRootDeclarationsAreNotClumpOccurrences(t *testing.T) {
	signatures := "func Enroll(orgID, sectionID, termID string) {}\nfunc Drop(orgID, sectionID, termID string) {}\nfunc Notify(orgID, sectionID, termID string) {}\n"
	for _, x := range []struct {
		name, path, pkg string
		want            []string
	}{
		{"composition-root-passes", "cmd/tool/wiring/wiring.go", "wiring", []string{}},
		{"library-fails", "lib/lib.go", "lib", []string{"data-clump fixture/lib.Enroll"}},
	} {
		t.Run(x.name, func(raw *testing.T) {
			h := &testHarness{T: raw}
			dir := h.module(map[string]string{x.path: "package " + x.pkg + "\n" + signatures})
			require.ElementsMatch(raw, x.want, smellsOf(h.investigate(dir, scopeConfig(clumpSmell))))
		})
	}
}

func TestCompositionRootDeclarationsAreNotVariantSites(t *testing.T) {
	kinds := "package kinds\ntype Kind string\nconst (A Kind = \"a\"; B Kind = \"b\")\nfunc Fetch(x Kind) {switch x {case A, B: println(x)}}\n"
	check := "\nimport \"fixture/kinds\"\nfunc Check(x kinds.Kind) {switch x {case kinds.A, kinds.B: println(x)}}\n"
	for _, x := range []struct {
		name, path, pkg string
		want            int
	}{
		{"second-site-in-composition-root-passes", "cmd/tool/main.go", "main", 0},
		{"second-site-in-library-fails", "lib/check.go", "lib", 1},
	} {
		t.Run(x.name, func(raw *testing.T) {
			h := &testHarness{T: raw}
			source := "package " + x.pkg + check
			if x.pkg == "main" {
				source += "func main() {}\n"
			}
			dir := h.module(map[string]string{"kinds/kinds.go": kinds, x.path: source})
			require.Len(raw, h.investigate(dir, scopeConfig(variantSmell)).Cases, x.want)
		})
	}
}
