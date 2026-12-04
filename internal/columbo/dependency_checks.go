package columbo

import (
	"go/ast"
	"strings"
)

const dependencySmell = "excessive-dependencies"

type dependencySite struct {
	file *file
	kind string
	node ast.Node
}

type dependencyCheck struct {
	id, ask, cure string
	sites         func(*engine, *declaration) []dependencySite
}

var dependencyChecks = []dependencyCheck{
	{"LC-1", "Is the collaborator received rather than built?", "Inject Dependency.", (*engine).builtCollaborators},
	{"LC-2", "Does this unit depend on an interface rather than a concrete I/O type?", "Declare an interface in this package listing only the methods called.", (*engine).concreteIOHeld},
	{"HC-1", "Does this adapter only move data, leaving decisions to its caller?", "Move the decision to the caller and pass the result.", (*engine).adapterDecisions},
}

func (a *engine) dependencyFailures(d *declaration) []Failure {
	failures := []Failure{}
	for _, check := range dependencyChecks {
		if sites := check.sites(a, d); len(sites) > 0 {
			failures = append(failures, check.failure(sites[0]))
		}
	}
	return failures
}

func (c dependencyCheck) failure(site dependencySite) Failure {
	source := site.file.receipt(site.kind, site.node.Pos(), site.node.End(), Detail{Subject: c.id})
	return Failure{Check: c.id, Ask: c.ask, Source: source, Quote: site.file.quoteNode(site.node), Cure: c.cure}
}

func (f *file) quoteNode(n ast.Node) string {
	text := string(f.data[f.tf.Offset(n.Pos()):f.tf.Offset(n.End())])
	line, _, _ := strings.Cut(text, "\n")
	return strings.TrimSpace(line)
}

func (a *engine) excessiveDependencies(d *declaration) error {
	failures := a.dependencyFailures(d)
	if len(failures) == 0 {
		return nil
	}
	c, e := a.newCase(d, dependencySmell, "")
	if e != nil || c == nil {
		return e
	}
	c.Failures = failures
	c.Clues = append(c.Clues, d.dependencyClue())
	c.Clues = append(c.Clues, d.dependencyUseClues()...)
	appendSources(c, d.depReceipts)
	a.report.Cases = append(a.report.Cases, *c)
	return nil
}
