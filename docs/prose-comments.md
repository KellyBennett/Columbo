# Prose comments

`prose-comment` fails by default when an analyzed production Go file contains any
non-directive comment. Existing comments are included; there is no Git baseline,
new-code filter, or positive allowance. This is an explicit source policy, not a
claim that every comment proves poor architecture.

The rule covers package documentation, declaration documentation, standalone and
inline comments, block comments, TODOs, empty comments, and commented-out code.
It uses parsed comment tokens, so strings containing URLs or comment delimiters
are not comments. Each line-comment token counts once; each block-comment token
counts once. One case per file contains a zero-limit count and a receipt for every
prohibited token. Locations use physical file coordinates, including with `//line`
and CRLF source. The case is anchored to the file's actual package clause, whose
explicit symbol is `<package import path>.<package-clause>`; it does not pretend
that file-level prose belongs to a function. Identity uses smell, file, package
clause symbol, and an empty key, so edits to comment text or line numbers do not
change the case ID.

The normal analysis scope applies: selected, build-active production source in the
invocation module. Test files, generated files, vendor, configured exclusions, and
inactive build variants remain outside that scope. Markdown documentation and
non-Go files are outside this Go rule.

## Machine input

The recognized spellings are defined in `internal/columbo/comment_directives.go`:

- Go build constraints (`//go:build`, legacy `// +build`), generation, embedding,
  linking, WebAssembly import/export, `//go:debug`, and the named compiler/cgo
  pragmas in the allowlist.
- Line directives (`//line` and `/*line ...*/`) and cgo `//export` directives.
- `//nolint` with optional linter names. A trailing justification after a second `//`
  is prose: the directive token stays exempt, and the receipt starts at the second `//`.
- Staticcheck `//lint:ignore` and `//lint:file-ignore`, including their reasons.
- Columbo `//columbo:ignore` directives, including their required justifications.
  Existing parsing, attachment, and justification checks still apply.
- The comment group attached to `import "C"`, which is executable cgo preamble
  input rather than ordinary Go documentation.

Recognition is syntactic. The consuming tool remains responsible for validating
arguments and placement. Unknown directive names are prohibited; there is no
blanket `//tool:anything` or `//go:anything` exemption. Additional tooling syntax
needs an explicit reviewed recognizer. A directive exempts only its token, never
adjacent prose (except the cgo preamble group, which cgo consumes as a unit).

## Triage

Each prohibited comment becomes one failure on the file's case. The failure
quotes the comment's first line, trimmed, and gives it one of three kinds from
fixed patterns. The kinds are one ordered table in
`internal/columbo/comment_triage.go`; the first kind whose pattern matches wins.

| Kind | Check | Detected by | Cure |
|---|---|---|---|
| Constraint | PC-2 | the words `must`, `never`, `only`, `unless`, `always`, `do not`, in any case | Inspect a candidate test and verify it enforces the rule before deleting the comment. Otherwise carry the rule in a type, name or guard, with a test. |
| Provenance | PC-1 | a ticket or spec id such as `ABC-123` (not `UTF-8` or `SHA-256`), a `file:line` citation such as `ledger/post.go:118`, or a date such as `2026-03-14` or `3/14/26` | "Delete it. The commit message carries provenance." |
| Narration | PC-3 | anything else | "Delete it." |

Constraint comes first, so a comment that matches both constraint and
provenance patterns is a constraint: the rule it states still needs a home
after the ticket id is gone.

The constraint cure looks for a candidate test to inspect. It reads every
`_test.go` file in the comment's package directory, including external
`_test` packages, and records which `Test*` function first names each
package-level identifier of the analyzed package. Files are read in name order
and functions in source order. The first identifier in the comment text that a
test names decides the cure. A test file that cannot be read or parsed adds no
names; it never fails the analysis. Test files stay outside the analysis scope.
The lookup matches names without resolving shadowed identifiers, checking
assertions, or applying test build constraints and signatures. A matching name
does not prove that the test runs or protects the rule. The cure asks the reader
to verify coverage before deleting the comment.

Each kind has a plain-word question, posted in place of its check id:

- PC-1: "Does this comment record history the commit message should carry?"
- PC-2: "Is this rule enforced by the code rather than stated beside it?"
- PC-3: "Does this comment say something the code cannot?"

Triage adds failures only. It does not change the case's identity, count,
receipts, verdict or suppression.

## Guidance to agents

The case's leads restate the triage table. Delete provenance and narration.
Before deleting a constraint, make sure something executable holds it: name the
package test that already pins it, or carry the rule in a type, name or guard
with a regression test that fails when the rule is broken. Test the actual
behavior, including negative behavior such as not sending an event or not
retrying an operation; do not substitute a test that searches for a particular
comment.

Do not delete an untested invariant without first protecting it, disguise prose
as a directive, mark handwritten files as generated, or move it into unused
strings.

## Policy and storage

```yaml
severity:
  prose-comment: fail
```

The normal `warn` and `off` configuration values are supported. There is no count
threshold to relax. Inline suppression of this file-wide rule is rejected, like
inline suppression of `data-clump`; directives suppressing other rules remain
valid machine input.

SQLite schema version 4 adds `prose-comment` to the permitted smell values. The
existing declaration relation also carries physical package-clause anchors for
file-wide findings. Those anchors have no function dependency inventory. Clue
`prose-comments` has `value > 0`, with one explicitly linked `prose-comment`
receipt per token. The existing summary, check annotations, severity handling,
and exit codes apply. Earlier snapshots remain untouched and require the matching
older reader, as with previous schema changes.
