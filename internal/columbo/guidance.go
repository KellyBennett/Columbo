package columbo

import "strings"

type advice struct {
	why, diagnosis string
	leads, avoid   []string
}

var adviceCatalog = map[string]advice{
	forwardingSmell:             forwardingAdvice,
	commentSmell:                commentAdvice,
	literalLayoutSmell:          literalLayoutAdvice,
	swappableSmell:              swappableAdvice,
	variantSmell:                variantAdvice,
	selectionSmell:              selectionAdvice,
	"duplicate-code":            {"Repeated syntax can hide shared policy and increase the cost of coordinated changes.", "The fragment anchored at {symbol} has matching Go AST structure elsewhere; names and literal values are ignored. This is a review lead, not proof of equivalent behavior.", []string{"Compare every duplicate-fragment receipt and identify knowledge that must change together.", "Share an operation only when the copies own the same policy."}, []string{boilerplateAvoid, "Treating structural similarity as semantic equivalence."}},
	"long-function":             {"Long functions can obscure responsibility boundaries and ownership.", "{symbol} exceeds the configured source-line limit; this may indicate responsibilities that deserve separate boundaries.", []string{"Look for cohesive responsibilities with different reasons to change.", "Move behavior toward the object that owns its data."}, []string{"Extracting arbitrary helpers solely to reduce the line count.", "Moving the same procedure into another file."}},
	"long-parameter-list":       {"Many parameters can obscure which inputs belong together.", "{symbol} exceeds the configured parameter limit; its inputs may represent a missing domain concept or mixed responsibilities.", []string{"Examine whether inputs form a cohesive domain object.", "Separate responsibilities that require different inputs."}, []string{"Bundling unrelated inputs into an opaque bag solely to reduce the count."}},
	"high-cognitive-complexity": {"Deep or repeated decision structures make behavior harder to follow.", "{symbol} exceeds the configured cognitive-complexity limit; its decision structure may need simplification.", []string{"Clarify early exits and simplify nested decisions.", "Examine whether variants deserve meaningful abstractions."}, []string{"Moving the same decision tree into trivial helpers solely to hide its score."}},
	dependencySmell:             {"A unit that builds its collaborators, holds a concrete I/O type, or decides inside an adapter is coupled to details its caller should own.", "{symbol} fails at least one dependency check named in this finding: a collaborator built in place, a concrete I/O type held outside an adapter, or a decision inside an adapter on a value that arrived from outside it.", []string{"Receive collaborators as parameters or fields that the composition root sets.", "Depend on a small interface declared where it is used, listing only the methods called.", "Keep an adapter to moving data: pass values into one query or call, map what comes back, and let the caller decide.", "Compare the constructed, supplied and consumed origins in the evidence; origin lists overlap and are not a score."}, []string{"Introducing a facade or moving code solely to hide a dependency.", "Declaring an interface that mirrors every method of the concrete type."}},
	"feature-envy":              {"Concentrated access to another value can indicate misplaced behavior.", "{symbol} meets the configured foreign-access and ratio conditions; behavior may belong nearer a qualifying foreign value. Zero own accesses satisfies the ratio condition once the foreign minimum is met.", []string{"Review each qualifying foreign value and its contributing accesses."}, []string{"Renaming or aliasing a collaborator solely to split the access count."}},
	"data-clump":                {"Repeated groups of named parameters or struct fields can indicate a missing shared concept.", "The parameter or field multiset anchored at {symbol} recurs at the configured support and size; it may represent a missing domain object.", []string{"Inspect the participating signatures and struct types for a shared domain concept.", "Introduce a parameter object only if the values belong together."}, []string{"Bundling unrelated values solely to silence the repeated-parameter rule."}},
	"cosmetic-extraction":       {"Single-use helper sequences can retain the original procedure's coupling while hiding its metrics.", "{symbol} has helper clusters meeting the configured overlap conditions, and candidate expansion exceeds a configured metric limit; this may be cosmetic decomposition even if the helper names sound meaningful.", []string{"Review the qualifying helpers with their shared inputs and dependencies.", "Establish cohesive boundaries with distinct ownership and collaboration."}, []string{"Creating stepOne/stepTwo/stepThree helpers solely to satisfy metrics.", "Treating a meaningful name as proof of a meaningful boundary.", "Suppressing the case without documented justification."}},
}

const (
	boilerplateAvoid        = "Extracting ordinary Go boilerplate or unrelated operations solely to remove a structural match."
	extractionWelcomeCopies = 3
)

type misfactoring struct {
	Avoid   string
	Sources []string
}

const misfactoringLimit = 3

var misfactorings = map[string][]misfactoring{
	"duplicate-code": {
		{"Telling the copies apart with boolean flags.", []string{"audit-107-duplicate-code-1"}},
		{"Merging the copies into a helper that takes two parameters of the same type.", []string{"audit-107-duplicate-code-2"}},
		{"Replacing per-type methods with reflection over struct tags, which turns a schema rename into a silent miss instead of a compile error.", []string{"audit-107-duplicate-code-3"}},
	},
	commentSmell:                {{"Putting deleted reasoning back as a comment elsewhere.", []string{"audit-107-prose-comment-1"}}},
	"high-cognitive-complexity": {{"Turning a switch on a kind into several boolean traits.", []string{"audit-107-high-cognitive-complexity-1"}}},
	dependencySmell:             {{"Moving construction into a helper the unit still calls.", []string{"audit-107-excessive-dependencies-1"}}},
}

func guidance(c *Case) {
	a := adviceCatalog[c.Smell]
	c.Why = a.why
	c.Diagnosis = strings.ReplaceAll(a.diagnosis, "{symbol}", c.Symbol)
	c.Leads = append([]string{}, a.leads...)
	c.Avoid = append(append([]string{}, a.avoid...), misfactoringAvoids(c.Smell)...)
}
func misfactoringAvoids(smell string) []string {
	avoids := []string{}
	for _, m := range misfactorings[smell] {
		avoids = append(avoids, m.Avoid)
	}
	return avoids
}

var commentAdvice = advice{
	why:       "A prose comment holds something that belongs elsewhere: provenance in the commit message, a rule in a type, name, guard or test, and narration nowhere, because the code already says it.",
	diagnosis: "The file contains prose comments prohibited by policy; recognized machine directives are exempt. Each comment is listed with its kind and cure. This proves a policy violation, not that the documented intent is unimportant.",
	leads:     commentLeads(),
	avoid: []string{
		"Deleting a comment that describes an untested invariant without first preserving that invariant in a regression test.",
		"Disguising prose as a machine directive, generated code, or an unused string.",
		"Writing tests that merely assert comment absence instead of the behavior the comment was intended to protect.",
	},
}
