package columbo

import (
	"fmt"
	"slices"
	"sort"

	"github.com/mibk/dupl/suffixtree"
	"github.com/mibk/dupl/syntax"
	"github.com/mibk/dupl/syntax/golang"
)

type duplicateIndex struct {
	engine    *engine
	tree      *suffixtree.STree
	nodes     []*syntax.Node
	files     map[string]*file
	groups    map[string][]Source
	threshold int
}

type duplicateGroup struct {
	key     string
	sources []Source
}

func (a *engine) findDuplicates() error {
	if a.config.Severity["duplicate-code"] == "off" {
		return nil
	}
	index := &duplicateIndex{engine: a, tree: suffixtree.New(), files: map[string]*file{}, groups: map[string][]Source{}, threshold: int(a.config.Counts["duplicate-tokens"])}
	if err := index.build(); err != nil {
		return err
	}
	index.find()
	a.duplicateGroups = index.copies()
	return nil
}

func (a *engine) duplicates() error {
	for _, group := range a.duplicateGroups {
		if err := a.reportDuplicateGroup(group); err != nil {
			return err
		}
	}
	return nil
}

func (index *duplicateIndex) build() error {
	for _, f := range index.engine.files {
		if f.included {
			if err := index.addFile(f); err != nil {
				return err
			}
		}
	}
	index.tree.Update(&syntax.Node{Type: -1})
	return nil
}

func (index *duplicateIndex) addFile(f *file) error {
	root, err := golang.Parse(f.path)
	if err != nil {
		return fmt.Errorf("duplicate-code: %w", err)
	}
	index.files[f.path] = f
	index.appendSyntax(root)
	return nil
}

func (index *duplicateIndex) appendSyntax(root *syntax.Node) {
	for _, node := range syntax.Serialize(root) {
		index.nodes = append(index.nodes, node)
		index.tree.Update(node)
	}
}

func (index *duplicateIndex) find() {
	for match := range index.tree.FindDuplOver(index.threshold) {
		units := syntax.FindSyntaxUnits(index.nodes, match, index.threshold)
		for _, fragment := range units.Frags {
			if source, ok := index.source(fragment); ok {
				index.groups[units.Hash] = append(index.groups[units.Hash], source)
			}
		}
	}
}

func (index *duplicateIndex) source(fragment []*syntax.Node) (Source, bool) {
	first, last := fragment[0], fragment[len(fragment)-1]
	f := index.files[first.Filename]
	owner := index.owner(f, first.Pos, last.End)
	if owner == nil {
		return Source{}, false
	}
	tokens := 0
	for _, node := range fragment {
		tokens += node.Owns + 1
	}
	return owner.source("duplicate-fragment", f.tf.Pos(first.Pos), f.tf.Pos(last.End), Detail{Subject: owner.symbol, Value: tokens}), true
}

func (index *duplicateIndex) owner(f *file, start, end int) *declaration {
	for _, d := range index.engine.declarations {
		if d.file == f && f.tf.Offset(d.syntax.Pos()) < end && f.tf.Offset(d.syntax.End()) > start {
			return d
		}
	}
	return nil
}

func uniqueDuplicateSources(sources []Source) []Source {
	sort.Slice(sources, func(i, j int) bool { return sourceLess(sources[i], sources[j]) })
	unique := []Source{}
	for _, source := range sources {
		if len(unique) == 0 || source.File != unique[len(unique)-1].File || source.StartOffset != unique[len(unique)-1].StartOffset {
			unique = append(unique, source)
		}
	}
	return unique
}

func (index *duplicateIndex) copies() []duplicateGroup {
	groups := []duplicateGroup{}
	for _, key := range sortedDuplicateKeys(index.groups) {
		if sources := uniqueDuplicateSources(index.groups[key]); len(sources) >= 2 {
			groups = append(groups, duplicateGroup{key, sources})
		}
	}
	return groups
}

func sortedDuplicateKeys(groups map[string][]Source) []string {
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (a *engine) reportDuplicateGroup(group duplicateGroup) error {
	c, err := a.duplicateCase(group)
	if err != nil {
		return err
	}
	c.duplicateEvidence(group.sources, int(a.config.Counts["duplicate-tokens"]))
	c.everyCopy(a, group.sources, a.repetitionCure(group.sources))
	a.report.Cases = append(a.report.Cases, *c)
	return nil
}

func (a *engine) duplicateCase(group duplicateGroup) (*Case, error) {
	first := group.sources[0]
	id, raw := identity("duplicate-code", first.File, first.Detail.Subject, group.key)
	if err := a.claimIdentity(id, raw); err != nil {
		return nil, err
	}
	c := caseFromSource("duplicate-code", a.config.Severity["duplicate-code"], first)
	c.ID = id
	return c, nil
}

func (c *Case) duplicateEvidence(sources []Source, threshold int) {
	c.Receipts = []any{}
	appendSources(c, sources)
	c.Clues = append(c.Clues,
		c.metric("duplicate-tokens", sources[0].Detail.Value).compare(threshold, ">=").supportedBy(sources),
		c.metric("duplicate-fragments", len(sources)).supportedBy(sources))
}

func (c *Case) everyCopy(a *engine, sources []Source, cure string) {
	for _, s := range sources {
		c.Failures = append(c.Failures, a.repetitionFailure(a.fromOwner(s), cure))
	}
	if len(sources) >= extractionWelcomeCopies {
		c.Avoid = slices.DeleteFunc(c.Avoid, func(line string) bool { return line == boilerplateAvoid })
	}
}
