package columbo

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
)

type commentKind struct {
	check  string
	ask    string
	lead   string
	detect func(text string) bool
	cure   func(text string, pins testPins) string
}

var (
	constraintWords   = regexp.MustCompile(`(?i)\b(must|never|only|unless|always|do not)\b`)
	ticketID          = regexp.MustCompile(`\b([A-Z][A-Z0-9]+)-\d+\b`)
	fileLineCitation  = regexp.MustCompile(`\b[\w./-]+\.[A-Za-z]+:\d+\b`)
	calendarDate      = regexp.MustCompile(`\b(\d{4}-\d{2}-\d{2}|\d{1,2}/\d{1,2}/\d{2,4})\b`)
	identifierWord    = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	notTicketPrefixes = []string{"UTF", "SHA"}
)

var commentKinds = []commentKind{
	{"PC-2", "Is this rule enforced by the code rather than stated beside it?",
		"A comment that states a rule (must, never, only, unless, always, do not) is a constraint. If a package test already pins it, delete it and name that test; otherwise carry it in a type, name or guard, with a test that fails when the rule is broken.",
		constraintWords.MatchString, constraintCure},
	{"PC-1", "Does this comment record history the commit message should carry?",
		"A comment that cites a ticket or spec id, a file:line, or a date is provenance. Delete it; the commit message carries provenance.",
		citesProvenance, fixedCure("Delete it. The commit message carries provenance.")},
	{"PC-3", "Does this comment say something the code cannot?",
		"Any other comment is narration. Delete it, and let names and structure say what it said.",
		func(string) bool { return true }, fixedCure("Delete it.")},
}

func commentLeads() []string {
	leads := []string{}
	for _, kind := range commentKinds {
		leads = append(leads, kind.lead)
	}
	return leads
}

func fixedCure(text string) func(string, testPins) string {
	return func(string, testPins) string { return text }
}
func constraintCure(text string, pins testPins) string {
	if test := pins.pinning(text); test != "" {
		return "Inspect " + test + " and verify it enforces this rule before deleting the comment. Otherwise carry it in a type, name or guard, with a test."
	}
	return "Carry it in a type, name or guard, with a test."
}
func citesProvenance(text string) bool {
	return fileLineCitation.MatchString(text) || calendarDate.MatchString(text) || citesTicket(text)
}
func citesTicket(text string) bool {
	for _, match := range ticketID.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(notTicketPrefixes, match[1]) {
			return true
		}
	}
	return false
}
func triage(text string) commentKind {
	return commentKinds[slices.IndexFunc(commentKinds, func(k commentKind) bool { return k.detect(text) })]
}
func (f *file) commentFailure(receipt Source, pins testPins) Failure {
	text := string(f.data[receipt.StartOffset:receipt.EndOffset])
	kind := triage(text)
	return Failure{Check: kind.check, Ask: kind.ask, Source: receipt, Quote: firstLine(text), Cure: kind.cure(text, pins)}
}
func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return strings.TrimSpace(line)
}

type testPins map[string]string

func (p testPins) pinning(text string) string {
	for _, word := range identifierWord.FindAllString(text, -1) {
		if test, ok := p[word]; ok {
			return test
		}
	}
	return ""
}

type testPinIndex map[*packages.Package]testPins

func (index testPinIndex) of(f *file) testPins {
	if pins, ok := index[f.pkg]; ok {
		return pins
	}
	pins := packageTestPins(filepath.Dir(f.path), f.pkg)
	index[f.pkg] = pins
	return pins
}
func packageTestPins(dir string, pkg *packages.Package) testPins {
	pins := testPins{}
	paths, _ := filepath.Glob(filepath.Join(dir, "*_test.go"))
	for _, path := range paths {
		parsed, _ := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if parsed != nil {
			pins.addTests(parsed, pkg)
		}
	}
	return pins
}
func (p testPins) addTests(parsed *ast.File, pkg *packages.Package) {
	for _, decl := range parsed.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "Test") && fn.Body != nil {
			p.addNames(fn.Name.Name, fn.Body, pkg)
		}
	}
}
func (p testPins) addNames(test string, body *ast.BlockStmt, pkg *packages.Package) {
	ast.Inspect(body, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok && packageLevel(pkg, ident.Name) {
			if _, seen := p[ident.Name]; !seen {
				p[ident.Name] = test
			}
		}
		return true
	})
}
func packageLevel(pkg *packages.Package, name string) bool {
	return pkg.Types != nil && pkg.Types.Scope().Lookup(name) != nil
}
