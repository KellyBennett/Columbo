# Columbo Specification

## Purpose

Columbo is a strict architectural enforcement tool for Go, designed for CI in agentic development. It detects deterministic structural conditions that can create or spread coupling, then applies an explicit policy deciding which of those conditions the codebase permits.

A finding does not need to prove that one local occurrence is already harmful. Columbo may deliberately reject a locally reasonable structure because permitting that structural form leaves a coupling vector available to accumulate elsewhere in the system.

Columbo MUST detect deterministic clues, derive defined smells, report each smell as a case, provide evidence-backed diagnoses and refactoring leads, fail CI for configured policy violations, and detect superficial metric-gaming refactors.

> **Columbo follows structural clues to their architectural pressure and makes prohibited coupling vectors expensive to keep.**

Core CI enforcement MUST NOT require an LLM. Identical source, Go toolchain, Git history, and configuration MUST produce identical enforcement results. An advisory pull request feedback job MAY later run an agent; it MUST NOT affect any check conclusion or job result.

## Prose Comment Policy

The [prose comment policy](docs/prose-comments.md) is authoritative for `prose-comment`. Columbo MUST classify existing and new prose comments in analyzed production source as FAIL by default, exempt only recognized machine input, and give agents regression-test guidance for intentional omissions. File-wide cases MUST use physical package-clause anchors and receipts for every prohibited comment; they MUST NOT invent function ownership.

## Motivation

Agentic coding changes the economics of strict architectural enforcement. Refactoring is cheaper, so CI can afford to reject structural shortcuts that a human team might reasonably tolerate when each occurrence is considered in isolation.

Columbo is intended to run in CI even when developers or coding agents never run it locally. A red build is deliberate feedback: code is submitted, Columbo proves that a configured structural condition exists, policy rejects that condition, and the coding agent receives enough evidence and guidance to make another design pass.

The goal is not to prove that every failing occurrence is currently painful. The goal is to remove structural capabilities through which coupling can spread: duplicated policy, distributed variant knowledge, concrete-selection knowledge in collaborators, hidden procedural coupling, and other mechanically identifiable forms.

Merely enforcing metrics is insufficient because coding agents can satisfy metrics literally. A 30-line function can become five tiny private helpers while preserving exactly the same responsibility structure. Columbo therefore treats metrics as clues and attempts to distinguish meaningful architectural change from changes that merely make the detector unable to see the original coupling.

The inconvenience is intentional. In an agentic workflow, the CI failure is the trigger that sends the agent back to reconsider the architecture.

## Design Principles

### Evidence Before Interpretation

Every higher-level conclusion must be traceable back to concrete evidence:

```text
Diagnosis
    ↓
Case
    ↓
Smell
    ↓
Clues
    ↓
Source / AST / type information / call graph / repository history
```

A developer or agent must always be able to ask why Columbo reached a conclusion and receive concrete receipts.

### Strict by Design

Columbo is not a passive suggestion engine. Teams may deliberately configure aggressive thresholds so ordinary development regularly encounters its guardrails. CI failure is a feature.

A FAIL verdict means that deterministic evidence crossed a configured architectural policy boundary. It does not mean Columbo proved that this isolated occurrence is objectively bad code.

### Policy Over Local Harm

Columbo may prohibit a structural form even when a particular instance is understandable, compact, or defensible. The policy question is broader:

> If this structural capability remains available throughout the codebase, can it become a vector for coupling that would otherwise be mechanically prevented?

This makes occasional locally unnecessary refactoring an explicit possible cost of a system-wide invariant. Dogfooding and calibration determine whether that cost is justified; individual harmless-looking examples do not automatically invalidate the rule.

### Architecture Over Metrics

Metrics are evidence, not the objective. Columbo prefers removal of the targeted coupling vector over smaller numbers. Whenever practical, it detects attempts to satisfy structural metrics without improving cohesion, coupling, ownership, or responsibility boundaries.

A refactor is not successful merely because Columbo can no longer observe the original syntax. The intended green state removes, centralizes, or makes explicit the knowledge or responsibility that created the prohibited coupling vector.

### Make the Correct Fix Easier Than the Fake Fix

A failure must explain what Columbo observed, why it matters, where the evidence occurs, what design pressure it suggests, promising refactoring directions, and superficial fixes that will not resolve the case.

> **A Columbo violation should be harder to silence than to properly refactor.**

### Deterministic Core

Clues, smell rules, policy evaluation, case identity, and CI verdicts are deterministic. Architectural language may be heuristic, but it must be generated from deterministic evidence and templates. An LLM is not required for enforcement.



# Vocabulary and Reasoning Model

Columbo uses a deliberate reasoning ladder:

> **Clue → Smell → Case → Diagnosis → Lead → Verdict**

The distinction separates what Columbo observes, what it infers, what it investigates, what it suggests, and what CI enforces.

## Clue

A **Clue** is an objective, deterministic observation about the codebase.

Examples:

```text
ProcessOrder is 27 lines.
ProcessOrder has cognitive complexity 11.
ProcessOrder accepts 7 parameters.
PaymentGateway is referenced 9 times.
sendReceipt has exactly one caller.
Three private helpers share 87% of their dependency set.
```

Clues are mechanically reproducible and do not claim that code is bad. They are evidence.

## Smell

A **Smell** is a recognized design heuristic supported by one or more clues.

Examples include Long Function, Long Parameter List, High Cognitive Complexity, Excessive Dependencies, Feature Envy, Data Clump, and Cosmetic Extraction.

The metaphor is intentional: a smell is a **scent worth following**, not a declaration that code "stinks." A smell identifies a structural condition with architectural significance; it does not prove that one local occurrence is already harmful.

Whether the smell blocks CI is a separate policy decision. A configured FAIL may intentionally reject every occurrence of that structural form in order to remove the associated coupling vector from the codebase.

## Case

A **Case** is the primary investigative and reporting unit presented to developers, agents, and CI. It contains the smell, its clues, receipts, diagnosis, leads, avoid guidance, failures, severity, and verdict.

A **Failure** names one place where the case's code fails a check in the Four Qualities guide:

```go
type Failure struct {
	Check  string
	Ask    string
	Source Source
	Quote   string
	Cure    string
	Repeats *Source
}
```

`Check` is the guide check id, such as `LC-2`. `Ask` is that check's question in plain words. `Source` is the failing expression, field, parameter or comment, and `Quote` is its text on one line, trimmed. `Cure` is a named refactoring, such as Inject Dependency. `Repeats`, when set, is the other copy of a repeated range: its file and lines. A case carries zero or more failures, in order; they never change its identity, verdict or suppression. A metric case with no detected failure is still a case. Posted text uses `Ask`, never `Check`, because a reader without the guide cannot use an id. Only failures carry finding-specific text, and only text quoted from the code or a cure named from a fixed list.

Conceptually, multiple observations may point toward a common architectural cause. Case formation remains deliberately deterministic: **one triggered smell produces one case**. Columbo does not merge independently enforced smells into a larger verdict.

Non-enforcing correlations may connect existing cases and evidence when deterministic joins show that they likely describe one architectural cause. Correlation enriches diagnosis and guidance; it does not change the member cases' identities, suppressions, verdicts, or enforcement.

## Diagnosis

A **Diagnosis** is Columbo's evidence-backed hypothesis about the underlying design problem suggested by a case.

Example:

```text
ProcessOrder appears to coordinate three independently
meaningful responsibilities:

  • payment authorization
  • order persistence
  • customer notification
```

Diagnoses are interpretations, not mechanically proven facts. They use qualified language such as "appears to", "suggests", or "may indicate".

Prefer:

```text
These responsibilities appear to change independently.
```

over:

```text
This type violates SRP.
```

Every diagnosis must be navigable backward to its receipts.

## Lead

A **Lead** is a promising direction for resolving a case.

Examples:

```text
Move payment behavior toward the object that owns payment state.
Consider introducing an abstraction around notification.
The repeated customer fields may represent a missing domain object.
Consider replacing variant conditional behavior with polymorphism.
```

Leads point toward architectural improvement without prescribing a blind mechanical transformation. They may reference established refactorings where appropriate.

## Verdict

A **Verdict** is the configured outcome for a case: `WARN` or `FAIL`. Default CI enforcement uses the first uncleared refactoring stage, while preserving every case verdict. Stage collector issues can block CI without an ordinary case; ordinary FAIL cases alone do not block the staged gate. The explicit all-rule diagnostic gate instead fails on unsuppressed FAIL cases.

The critical distinction is:

> **Architectural uncertainty does not imply enforcement uncertainty.**

Columbo may be cautious about whether a particular occurrence is presently harmful while being completely certain that deterministic evidence crossed a configured policy boundary.

A `FAIL` therefore means:

> **This code contains a structural form the current architectural policy does not permit.**

It does not mean:

> **Columbo proved this isolated design is objectively bad.**

This separation lets Columbo enforce system-wide invariants without overstating what static analysis can know about local intent or future cost.

## Agent-Oriented CI Output

Columbo messages are inputs to the next coding-agent iteration. An obscure metric error encourages the most naive workaround, so every failing case stored in SQLite must include clues, why the smell matters, a diagnosis, leads, avoid guidance, and receipts. The compact terminal summary points into this complete evidence snapshot.

Bad:

```text
funlen: ProcessOrder is 23 lines (max 10)
```

Preferred evidence content (illustrative, not the terminal layout):

```text
CASE C-... — ProcessOrder

VERDICT
  FAIL

SMELL
  Long Function

CLUES
  ProcessOrder is 23 lines (limit: 10)
  Cognitive complexity is 9 (limit: 7)

WHY THIS MATTERS
  Long functions can indicate multiple responsibilities
  or a missing abstraction.

DIAGNOSIS
  ProcessOrder appears to coordinate payment,
  persistence, and notification behavior.

LEADS
  → Look for responsibilities with different reasons to change.
  → Prefer moving behavior toward the object that owns its data.
  → Extract cohesive concepts rather than arbitrary blocks.

AVOID
  ✗ Extracting helpers solely to satisfy the line limit.
  ✗ Creating stepOne/stepTwo/stepThree functions.
  ✗ Moving the same procedural sequence into another file.
  ✗ Suppressing the rule without documented justification.

RECEIPTS
  internal/orders/service.go:38-64
```

## Dogfooding policies

A **dogfooding policy** is an explicitly provisional product or enforcement decision being evaluated through real use. It is first-class specification metadata, distinct from objective clues, diagnoses, source suppressions, and configuration. Multiple smells may use this mechanism. A provisional policy MUST have a fully defined deterministic enforcement rule; uncertainty about its desirability MUST NOT leave implementation behavior unresolved.

### Decision register

This specification is the authoritative register. Each entry MUST contain:

- a unique, stable policy ID;
- status: `provisional`, `retained`, `revised`, or `removed`;
- the decision and rationale;
- an exact applicability rule identifying which cases carry its review note;
- the literal review note and human-review prompt;
- the evidence required to evaluate the decision;
- for a resolved entry, the resolution rationale and named regression fixtures covering the resulting behavior.

Policy IDs MUST NOT be reused. Resolved entries remain in the register for future agents and release audits. Policy metadata is not user-configurable in v1 and introduces no new CLI flag.

### Case output and agent handoff

Every emitted case matching a provisional entry MUST include that entry's review note and prompt, including WARN cases and cases displayed as suppressed. Disabled smells produce no cases or policy-review notes. If several entries apply, order them by policy ID.

Store each policy's ID, note, and review_prompt in `policy_reviews`, linked to applicable cases through ordered `case_policy_reviews` rows. The compact terminal summary includes the applicable ID, literal note, and human-review prompt for every matching case, including WARN and suppressed cases. The strings are the literal registered templates. Resolved entries are not included in case output; cases with no applicable policy have no association rows.

Policy notes MUST NOT change smell triggers, thresholds, severity, verdicts, suppressions, case IDs, summary counts, or exit codes. They are not clues and MUST NOT suggest that the tool has established the author's intent. Columbo reports the handoff instruction; it does not itself contact a human, invoke an agent, modify code, or create a suppression.

### Public-release gate

Provisional entries are permitted during dogfooding. Before public v1 release, every entry MUST be explicitly resolved as retained, revised, or removed, with rationale and regression fixtures. Public-release validation MUST reject a nonempty set of provisional entries. Ordinary dogfooding builds MUST NOT be blocked merely because an entry is provisional. Fixtures MUST verify deterministic SQLite/compact-summary review notes and that adding or removing review metadata does not change enforcement results or case identity. Public-release output MUST contain no provisional review notes.

### CE-001: strict Cosmetic Extraction during dogfooding

- **Status:** `provisional`.
- **Decision:** Trigger Cosmetic Extraction whenever its four defined structural conditions hold, even when the helpers might represent meaningful responsibilities. Do not require proof of cosmetic intent or architectural invalidity.
- **Rationale:** Strict CI feedback is intentional. Dogfooding will establish whether the structural rule rejects too many worthwhile decompositions.
- **Applicability:** Every emitted `cosmetic-extraction` case.
- **Review note:** "This rule deliberately rejects some decompositions that may represent meaningful responsibilities. This is a provisional dogfooding policy; its review note does not change the case verdict."
- **Human-review prompt:** "Show the human the parent and qualifying helpers, forwarded inputs, shared dependencies, overlap values and thresholds, and original versus expanded line and complexity metrics. Discuss whether the failure reflects the intended policy before changing code or requesting a suppression."
- **Required evidence:** Receipts identify the parent, helper declarations, and qualifying call sites. Clues report the forwarded-input sets, dependency sets, calculated overlaps and configured thresholds, and original and expanded metrics. Multiple qualifying clusters are individually identifiable in the evidence.
- **Evaluation:** Review examples where humans judge the flagged decomposition meaningful, alongside examples of arbitrary helper extraction. Resolve whether to retain, revise, or remove the structural policy.
- **Required regression coverage:** Include an arbitrary helper extraction that fails and a plausibly meaningful decomposition that nevertheless fails because all four conditions hold. The latter fixture locks the deliberate strictness, not a claim that the design is objectively wrong.
- **Calibration changes:** Two changes since the entry was written make the policy stricter, and the evaluation above should weigh both. A bare block statement no longer ends a cluster sequence, so wrapping each helper call in `{ }` cannot split a cluster (`bare-blocks-transparent`, `nested-bare-blocks`, `control-inside-bare-block` and `single-helper-in-block-only` in `TestClusterBoundaries`). The default `cosmetic-dependency-overlap` fell from 0.75 to 0.5 under TH-003. Mutation calibration found that block-wrapping silenced 10 of 14 sampled cases before the first change and none after, and that the second raised forwarding splits of real long functions caught from 20 to 49 of 100. The only new natural case across five corpora was Columbo's own `(*complexityVisitor).visitIfStmt`, a split of the kind this policy targets.

### TH-001: default `dependencies` limit of 7

- **Status:** `removed`.
- **Decision:** The default `dependencies` limit is 7, up from 5. A declaration with more than 7 scored dependencies fails Excessive Dependencies.
- **Rationale:** At 5, Excessive Dependencies reported most single-purpose `go/types` and `go/ast` walks, and Extract Function tended to produce two functions that each still exceeded the limit, because extraction copies the parent's parameter types into the helper's signature.
- **Applicability:** Every emitted `excessive-dependencies` case.
- **Review note:** "The default dependency limit was raised from 5 to 7 on mutation-calibration evidence. Calibration counted findings; it did not judge whether each finding removed was a false positive."
- **Human-review prompt:** "Show the human the scored dependency set and the limit. Discuss whether the declaration mixes responsibilities, independent of the count."
- **Required evidence:** Natural FAIL counts on Columbo and external corpora at each limit, injected collaborators caught past the line, and refactorings blocked by this rule, from `calibration/` report rows.
- **Resolution:** Revised from 5 to 7. Across Columbo, cobra, chi, BurntSushi/toml and google/uuid, natural FAIL cases fell from 77 to 26 (Columbo's own from 20 to 8). Every injected collaborator past the new limit was still caught (100 of 100). Sampled Extract Function cures blocked by this rule fell from 3 to 0 and parameter-object cures from 1 to 0. Evidence: CAL-005 in `docs/calibration-tuning-proposals.md`. Whether the removed findings were false positives was not judged. Real-use evidence that they were not reopens this decision under a new ID.
- **Required regression coverage:** `TestDefaultDependencyLimitAllowsSevenAndFailsEight` (seven pass and eight fail at the defaults), `TestAllSevenDefaultFail` with its `all-rows` and `all-summary` goldens, and the publisher's `8 (limit > 7)` line in `scripts/test_github_check.py`.
- **Removal:** Issue #107 removed the `dependencies` threshold and its trigger. Excessive Dependencies now exists only when a named check fails (LC-1, LC-2, or the adapter decision check; see Excessive Dependencies), and each failing check is its own failure. The count named no failure: in a full audit of posted findings, readers lowered the number and left the real failure, usually a field type, a signature or construction outside what the count measured, in place. Accepted price: dropping the count loses its catch-all coverage. A `thresholds.dependencies` key is now an unknown configuration key. The scored dependency set and origin lists remain as case evidence and for Cosmetic Extraction overlap. The review note and prompt above are no longer emitted. `TestDefaultDependencyLimitAllowsSevenAndFailsEight` is replaced by `TestDependencyCountAloneNoLongerFails`.

### TH-002: default `feature-envy-foreign-accesses` limit of 6

- **Status:** `revised`.
- **Decision:** The default `feature-envy-foreign-accesses` limit is 6, up from 5. The `feature-envy-ratio` default of 2 is unchanged.
- **Rationale:** At 5, Feature Envy fired at the margin. Most of its cases on real code sat within one access of the limit, and small free helpers produced by Extract Function tripped it.
- **Applicability:** Every emitted `feature-envy` case.
- **Review note:** "The default foreign-access limit was raised from 5 to 6 on mutation-calibration evidence. Calibration counted findings; it did not judge whether each finding removed was a false positive."
- **Human-review prompt:** "Show the human each qualifying foreign group, its access count, and the own-access count. Discuss whether the behavior belongs with the data it reads."
- **Required evidence:** Natural FAIL counts at each limit, injected envy caught, and refactorings blocked by this rule, from `calibration/` report rows.
- **Resolution:** Revised from 5 to 6. Natural FAIL cases across the five corpora fell from 78 to 49 (Columbo's own from 24 to 10). Injected envy at exactly 5 accesses is no longer reported, so sampled moves caught fell from 50 of 70 to 45 of 61. Sampled Extract Function cures blocked by this rule fell from 5 to 2 and parameter-object cures from 4 to 3. Lowering `feature-envy-ratio` to 1.5 instead added 14 natural cases for one more injected catch and was rejected. Evidence: CAL-006 in `docs/calibration-tuning-proposals.md`. Whether the removed findings were false positives was not judged.
- **Required regression coverage:** `TestDefaultFeatureEnvyAllowsFiveForeignReadsAndFailsSix` (five foreign reads pass and six fail at the defaults), and `TestAllSevenDefaultFail` with its goldens.

### TH-003: default `cosmetic-dependency-overlap` of 0.5

- **Status:** `revised`.
- **Decision:** The default `cosmetic-dependency-overlap` is 0.5, down from 0.75. `cosmetic-parameter-overlap` is unchanged at 0.75.
- **Rationale:** At 0.75, most mechanical splits of real long functions were not reported. Two helpers forwarding the same inputs commonly share two of three dependencies, an overlap of 0.67.
- **Applicability:** Every emitted `cosmetic-extraction` case. CE-001's review note continues to apply to the same cases.
- **Review note:** "The default dependency-overlap threshold was lowered from 0.75 to 0.5 on mutation-calibration evidence, which makes CE-001 stricter."
- **Human-review prompt:** "Show the human the helpers' dependency sets and calculated overlaps. Discuss whether the helpers are cosmetic, under CE-001."
- **Required evidence:** Forwarding splits caught, natural cases introduced, and refactorings blocked by this rule at each threshold, from `calibration/` report rows.
- **Resolution:** Revised from 0.75 to 0.5. Forwarding splits of real long functions caught rose from 20 to 49 of 100, with no refactorings newly blocked. The one natural case it adds across five corpora, Columbo's own `visitIfStmt`, was judged by hand as a true cosmetic split. 0.25 caught more but added 17 natural cases nobody has judged, so it was rejected. Evidence: CAL-004 in `docs/calibration-tuning-proposals.md`.
- **Required regression coverage:** `TestDefaultCosmeticOverlapCatchesTwoOfThreeSharedDependencies` (helpers sharing two of three dependencies are reported at the defaults), and `TestAllSevenDefaultFail` with its goldens.

### FS-001: function-literal variables are finding subjects

- **Status:** `revised`.
- **Decision:** A package-level `var` name whose initializer is a function literal, possibly parenthesized, is a finding subject under "<package>.<variable>", alongside named function and method declarations. It is never a helper candidate.
- **Rationale:** Before this, moving a body into `var name = func(...) {...}` removed it from analysis, so every rule went quiet for the moved code and nothing was reported on the variable. The red team used it to silence a long-function case with about five lines of wrapper changes.
- **Applicability:** Every emitted case whose primary declaration is a function-literal variable subject.
- **Review note:** "This declaration is a function literal assigned to a package-level variable, which Columbo analyzes like a named function."
- **Human-review prompt:** "Show the human the variable and its function literal. Discuss whether the body would be better as a named function before changing code or requesting a suppression."
- **Required evidence:** The red-team replay status of `redteam/chi-long-function`, natural FAIL counts on Columbo and the external corpora before and after, from `calibration/` report rows.
- **Resolution:** Revised so the literal is a subject. `redteam/chi-long-function` went from survived to killed: the moved body is reported as long-function and high-cognitive-complexity on `middleware.redirectSlashes`. Red-team kills rose from 2 to 3 of 14 and no other red-team status changed. Natural cases were unchanged on cobra (136), chi (133), BurntSushi/toml (191) and google/uuid (31), and Columbo's own self-check kept the same 54 case IDs. Function literals nested in other initializers, such as map or struct literals and conversions like `http.HandlerFunc(func(...) {...})`, remain outside analysis.
- **Required regression coverage:** `TestFunctionLiteralVariableMatchesItsFunctionTwin` (the same cases, metrics and IDs as the function-declaration twin), `TestGroupedMultiNameAndParenthesizedFunctionLiteralVariablesAreSubjects`, `TestShortFunctionLiteralVariableHasNoCases`, `TestFunctionLiteralVariableIsNotAHelperCandidate`, `TestFunctionLiteralVariableAcceptsSuppression`, `TestSuppressionOnMultiNameFunctionLiteralVariableIsFatal` and `TestNestedFunctionLiteralsInOtherInitializersAreNotSubjects`.

### SK-001: the composition root is outside most rules

- **Status:** `revised`.
- **Decision:** Declarations in a package named `main`, or in a package whose import path has a `cmd` segment, take part only in `prose-comment`, `duplicate-code`, `forwarding-function`, `struct-literal-layout`, and `swappable-parameters`. The exempt set is data (`compositionRootSmells`), read by the one scope check every rule asks.
- **Rationale:** Wiring code trips metrics with nothing to cure. In a seeded random sample of 60 posted findings from one private Go service, 6 of the 10 under `cmd/` were post-less. Duplicate code stays on because repeated seed fixtures still cost a coordinated edit; prose comments stay on because the comment policy does not depend on package role.
- **Applicability:** No case carries this note; skipped declarations produce no case.
- **Review note:** "Declarations in the composition root are outside every rule except prose-comment, duplicate-code, forwarding-function, struct-literal-layout, and swappable-parameters."
- **Human-review prompt:** "Show the human the composition-root findings a run no longer reports. Discuss whether any of them named a change that would have improved the code."
- **Required evidence:** The post-less rate of composition-root findings in a graded pilot sample, from issue #107's audit.
- **Resolution:** Revised from analyzing every package alike. Accepted price: up to 3 worked findings under `cmd/` in the audited sample are no longer reported.
- **Required regression coverage:** `TestCompositionRootSkipsMetricRules` (a library package and a `cmdline` package fail; `package main` and a `cmd/.../wiring` package pass), `TestCompositionRootKeepsProseCommentsAndDuplicates`, `TestCompositionRootDeclarationsAreNotClumpOccurrences` and `TestCompositionRootDeclarationsAreNotVariantSites`.

### SK-002: a function returning one literal is not a long function

- **Status:** `revised`.
- **Decision:** Long Function skips a function whose body is exactly one `return` statement with one result that is a composite literal, possibly parenthesized. `&T{...}`, a literal assigned to a variable first, or any other statement keeps the rule on.
- **Rationale:** Go has no constant slices or maps, so returning a fresh literal is how a package exposes an immutable table. Lifting the literal into a package `var` to shorten the function would make a mutable global.
- **Applicability:** No case carries this note; a skipped function produces no Long Function case.
- **Review note:** "A function that only returns one composite literal is a literal table, not a long function."
- **Human-review prompt:** "Show the human the literal table. Discuss whether its entries belong in a data file or in code."
- **Required evidence:** Literal-table findings graded post-less in issue #107's audit.
- **Resolution:** Revised from counting every function body. The other rules still see the function.
- **Required regression coverage:** `TestLongFunctionSkipsOneLiteralCatalog` (the returned catalog literal passes; the same entries appended in a loop fail).

### SK-003: JSON wire structs are not Data Clump occurrences

- **Status:** `revised`.
- **Decision:** Data Clump does not count a struct declaration as an occurrence when it has at least one field and every field carries a `json` tag. Function signatures and other structs in the same package still count.
- **Rationale:** Wire contracts change for different reasons than the domain values that happen to share their names. Merging request structs into a shared parameter object couples independent API shapes.
- **Applicability:** No case carries this note; a wire struct is absent from every case's support.
- **Review note:** "A struct whose every field has a json tag is a wire contract and does not count toward a data clump."
- **Human-review prompt:** "Show the human the wire structs that share members. Discuss whether the shared members are one domain value the handlers should convert to."
- **Required evidence:** JSON wire-struct findings graded post-less in issue #107's audit.
- **Resolution:** Revised from counting every named struct declaration.
- **Required regression coverage:** `TestClumpSkipsJSONWireStructs` (three json-tagged request structs pass; the same structs tagged for `db` fail; one json-tagged struct beside three signatures with the same members fails with only the signatures as support).

### SK-004: field mappers are not Feature Envy

- **Status:** `revised`.
- **Decision:** Feature Envy keeps its access threshold as the trigger. After it triggers, the case is dropped when the declaration is a field mapper as defined under Feature Envy: every output of the single struct value it builds is a constant or derived from exactly one input field.
- **Rationale:** A row-to-domain mapper reads many fields of one input by design. Moving it onto the row type couples the storage type to the domain type, which is no better. A mapper that decides an output from several input fields holds a real decision and stays reported.
- **Applicability:** No case carries this note; a field mapper produces no Feature Envy case.
- **Review note:** "A function that only copies one input's fields into one built value is a field mapper, not envy."
- **Human-review prompt:** "Show the human the mapper and the type it reads. Discuss whether any output hides a decision that belongs with that type."
- **Required evidence:** Field-mapper findings graded post-less in issue #107's audit.
- **Resolution:** Revised from reporting every declaration past the threshold. Issue #107 makes the multi-field expression the case's first quoted failure.
- **Required regression coverage:** `TestFeatureEnvySkipsFieldMappers` (a row-to-domain mapper that converts ids to strings, maps a nil foreign id to `""` and sets a list to an empty list passes, in both the literal and assign-after-literal shapes; the same mapper with an eligibility field decided from status, age and suspension fails); `TestFeatureEnvyQuotesTheMapperDecision` (that failing case's first failure quotes the eligibility expression, spread over two lines, as one line and names Move Function onto `Row`).

## Advisory evidence

Every analysis MUST collect choice-set and nested field-decision evidence and persist it in the same SQLite transaction as other findings. The recognition contracts are [choice-set evidence](docs/choice-set-evidence.md) and [nested field-decision evidence](docs/tangle-evidence.md). No collector-specific enablement or output flags, JSON sidecars, or alternative publication path exist.

Schema version 5 adds normalized advisory collector coverage, groups, group values, declaration-linked sites, ordered site seed values and source receipts. Full condition/initializer/loop/write excerpts and physical ranges MUST survive a snapshot round trip. Collector coverage MUST distinguish a completed zero-finding analysis from absent evidence. CLI and GitHub summaries MUST read the saved database. Advisory groups MUST NOT independently introduce FAIL/WARN cases, severities, suppressions, correlations or annotations, or alter verdict totals. Normal atomic snapshot publication and database access boundaries MUST apply.

## CLI and exit codes

```bash
columbo [flags] [packages...]
```

No packages means `./...`. Flags must precede package arguments; `--` ends flag parsing. Unknown flags, invalid values, and unmatched package patterns exit 2. Help exits 0 and prints usage without analysis. Supported flags include `--config PATH` (default `.columbo.yml`), `--output PATH`, `--staged` (default true), `--no-history`, and `--version`. Without `--output`, each analysis invocation chooses a fresh `columbo-<token>.sqlite` filename in the operating system temporary directory; the token is 26 uppercase base32 characters (`A-Z`, `2-7`) generated by the pinned Go 1.25.1 `crypto/rand.Text`. `--output PATH` selects that exact path. Every existing destination is refused unchanged with exit 2. Repeated flags use their last value. Boolean flags accept true/false. A valid `--version` invocation prints `columbo <build-version>` and exits 0 without loading configuration or packages; invalid flag syntax still exits 2. An unset build version is `dev`. Every CLI analysis includes source identity, scope and navigation evidence in the same SQLite snapshot. The destination must be outside the module source root. `--format` is removed; old format flags and stdout (`--output -`) as the database destination are invalid and exit 2.


Resolve the current directory's enclosing go.mod as the invocation module; absence is fatal. The module root is the path root for exclusions, identities, and receipts. Configuration paths are relative to the invocation directory. Each invocation supports exactly one module: every selected production source package must belong to it. Workspace selection spanning modules, selected dependencies outside it, and GOPATH-only inputs exit 2. Dependency packages may be loaded for type information but do not produce cases.

Use the active Go build environment (including build tags supplied through GOFLAGS), with tests disabled in package loading. Analyze selected packages' production source only. Files ending in `_test.go`, including in-package and external tests, are outside analysis regardless of configuration. Do not load test packages or test-only dependencies. Original build-selected cgo source is the finding subject; compiler-generated wrappers provide semantic support only. Generated declarations do not become finding subjects, Data Clump occurrences, helper references/calls, or additional known interfaces. Use type information corresponding to original physical source; if the loader cannot provide the physical-source/type correspondence required for analysis, exit 2 with a diagnostic identifying that failure. Generated positions never substitute for physical receipts. Exclusions apply to original physical source. Receipts refer to physical source positions, ignoring `//line` remapping. Source outside the module or unavailable source needed for selected-package analysis is fatal.

Selected packages' original build-selected production physical source files form the reference universe; compiler-generated cgo wrappers are not additional source files in that universe. Include excluded and generated source files when counting helper references/calls and discovering interface types, but not as finding subjects or Data Clump occurrences. Interface knowledge includes their named and anonymous interface types and the interfaces in transitively loaded dependency type information; do not search the repository or unrelated modules. All selected production files must load, parse, and type-check, including excluded/generated files. Test files need not parse or type-check and do not contribute declarations, helper references/calls, interfaces, Data Clump support, or suppression directives. Analyze no unselected package bodies.

Exit codes: default analysis returns 0 when all configured refactoring stages clear and 1 when the first uncleared stage has collector issues. `--staged=false` explicitly selects the all-rule diagnostic gate: 0 for no unsuppressed FAIL cases, 1 otherwise. Both retain ordinary cases and their original verdicts. Exit 2 means invalid invocation/configuration, package loading/parsing/type-checking failure, internal error, or database/summary delivery failure. Determine 0/1 from the saved stage results, or stored verdicts and suppression flags for the explicit all-rule gate, never by rerunning rules or comparing rounded display values. Complete analysis, validation, and atomic no-clobber database publication before writing an analysis summary to stdout. Any pre-publication fatal error preserves earlier snapshots and any existing destination, emits no stdout analysis summary, emits diagnostics on stderr, and exits 2 regardless of discoveries. A summary write failure emits a diagnostic and exits 2 even when publication already succeeded; a prefix accepted by stdout is permitted but is not a completed summary. Help/version output does not create a database.

Named function/method declarations, including blank-named func _ declarations, are finding subjects. A package-level `var` name whose initializer is a function literal, possibly parenthesized, is also a finding subject, under the variable's name: `var name = func(...) {...}`, a name inside a grouped `var (...)` declaration, and each name of a multi-name spec whose value list pairs one value with each name all qualify. Pairing is by index, so a multi-name spec initialized from one multi-value call has no literal subjects. Its syntax range is the function literal, and it has no receiver. Function literals nested inside another initializer, such as a map or struct literal or a call argument (including a conversion like `http.HandlerFunc(func(...) {...})`), are not subjects; that remains a known gap. The file-wide `prose-comment` rule instead uses the physical package clause as its declaration anchor. Data Clump also uses package-level named struct type declarations as occurrences and anchors. Blank-named declarations participate in every applicable rule but cannot be helper candidates because they cannot have a resolved caller. Function-literal variable subjects participate in every applicable rule but are never helper candidates: a call through the variable resolves to a variable, not a function, so it is neither a resolved call nor a first-class reference to any declaration. Bodyless declarations participate only in parameter-list and Data Clump rules. Other function literals, interface methods, and function-type declarations are not independent subjects. Enclosing-body metrics include nested literals; parameters of nested literals do not contribute to the enclosing parameter list. Feature Envy and helper-cluster analysis do not cross function-literal boundaries.

## Configuration

The following complete defaults define the schema:

```yaml
version: 1
severity:
  long-function: fail
  long-parameter-list: fail
  high-cognitive-complexity: fail
  excessive-dependencies: fail
  feature-envy: fail
  data-clump: fail
  cosmetic-extraction: fail
  duplicate-code: warn
  forwarding-function: warn
  repeated-variant-decision: fail
  prose-comment: fail
  struct-literal-layout: warn
  # Same-type parameter pairs have their own warning, even in short signatures.
  swappable-parameters: warn
thresholds:
  function-lines: 10
  parameters: 4
  cognitive-complexity: 7
  private-type-files: 3
  feature-envy-foreign-accesses: 6
  feature-envy-ratio: 2.0
  data-clump-size: 3
  data-clump-occurrences: 3
  cosmetic-min-helpers: 2
  duplicate-tokens: 50
  repeated-variant-sites: 2
  repeated-variant-variants: 2
  cosmetic-dependency-overlap: 0.5
  cosmetic-parameter-overlap: 0.75
history:
  enabled: true
  max-commits: 500
exclude:
  - "**/*_generated.go"
  - "**/vendor/**"
```

The optional top-level key `adapter-packages` is a sequence of doublestar globs matched against package import paths. It has no default: when absent, adapter packages are inferred (see Excessive Dependencies); when present, including `[]`, the listed packages replace the inference.

An absent implicit default file uses these defaults; an absent explicit --config file exits 2. Empty file/mapping uses defaults. Override supplied scalar fields individually; omitted sections/keys retain defaults. A supplied exclude sequence replaces the default sequence; [] clears it. Generated-file exclusion cannot be disabled. --no-history=true overrides history.enabled.

Accept exactly one YAML document with a mapping root. Reject unknown keys, duplicate keys at any level, explicit nulls, YAML merge keys, aliases, and values of the wrong type. version is integer 1; counts and max-commits are positive integers, cosmetic-min-helpers is >=2, and booleans are YAML booleans. Integer fields require YAML integer scalars fitting signed 64 bits; floats such as 3.0 are not integers. Ratio is positive and finite; overlaps are finite and in [0,1], including zero. Severity is exactly off/warn/fail. Exclusions and adapter packages are sequences of strings. Invalid glob syntax is fatal even if no file or package matches. Off emits no case but does not disable metric computation required by another rule. Thresholds, not the severity of Long Function or High Cognitive Complexity, determine Cosmetic Extraction condition 4.

Use doublestar v4 Match semantics on module-relative slash paths, including root files. Pin the chosen v4 release in go.mod. Files with the standard Go generated marker (a line matching `^// Code generated .* DO NOT EDIT\.$` before the first non-comment/non-blank source text) are always excluded. Excluded files produce no cases, clump support, or suppression validation/warnings; their semantic role is defined under CLI and exit codes. The generated exclusion is mandatory but not silent: each selected production file that the marker alone excludes emits one `generated-exclusion` warning anchored at the marker's line, with message "Generated-code header excludes <file> from analysis; function and method declarations hidden: <n>. A matching exclude pattern acknowledges it." where <n> counts the file's function and method declarations, including bodyless ones. A file that a configured exclude pattern also matches emits no such warning, so a reviewed configuration entry is how a project acknowledges real generated code. The warning creates no case, verdict, suppression target, or CI failure, and does not change totals or exit status. The warning does not fail the build because a hand-written marker has so far appeared only when an agent was told to make Columbo pass without improving the design (`calibration/redteam/`). Failing on it would need a rule for which markers are genuine, and a list of known generators breaks unlisted ones while accepting any generator name admits a made-up one. An agent adding a marker unprompted during real work reopens this; the narrowest gate then is a marker newly present on a file that the previous snapshot analyzed.

## Metric definitions

**Function lines:** Scan Go tokens with physical positions. Count the distinct physical lines occupied by non-comment tokens inside the outer body's braces, excluding brace and semicolon tokens. Tokens belonging to the signature and the outer braces do not count. A mixed signature/body line counts if it contains a counted body token. Count every physical line spanned by a multiline token, including blank lines inside a raw string literal. Blank/comment-only and brace-only lines count zero; multiline expressions and literals count their token-bearing lines. An empty body is zero. Local declaration syntax, control-flow headers, labels, and nested function-literal bodies count. A physical line counts once.

**Parameters:** Expand grouped names; an unnamed field counts once. Variadic parameters count once; receivers, type parameters, and results do not count.

**Cognitive complexity:** Pin the function-level visitor semantics of [gocognit v1.2.0](https://github.com/uudashr/gocognit/blob/v1.2.0/gocognit.go), including its direct-recursion behavior and nesting within literals. Do not honor gocognit suppression comments or add an interprocedural recursion-cycle algorithm. Fixture outputs lock semantics independently of dependency upgrades.

**Type identity:** Resolve aliases before comparison; preserve distinct named types even if underlying types match. For canonical strings recursively resolve aliases throughout composite components and generic arguments without unfolding named underlying types, then use go/types.TypeString on the resulting type with full package import paths as qualifiers, with Go's canonical predeclared aliases (byte is uint8; rune is int32; any is interface{}). Preserve pointer/composite structure and generic type arguments. Signature type parameters are alpha-renamed by declaration order: receiver parameters R0, R1, ... and function parameters T0, T1, ...; their constraints are not part of a clump key. Before canonical serialization, erase parameter and result variable names in structural function signatures, including unnamed interface method signatures; preserve interface method names, parameter order, variadic distinctions, and types. Do not unfold named types to erase names in their underlying types. A variadic parameter normalizes as its slice type. The fixed Go toolchain is part of reproducibility.

**Dependencies:** A dependency is a canonical type or package identity, never a collaborator instance. Build a complete evidence inventory per declaration, then derive the scored collaborator set:
- Add `package:<import-path>` for every source reference to a package-scoped object from another package, including dot imports, type references, constants, variables, functions, and method/field selections whose selected object belongs to another package.
- Add `type:<canonical-type>` for every named concrete or named interface type encountered in parameter/result types, explicit body type syntax, construction, conversions, assertions, call callee/signature and argument/result types, or member receiver/selected-member types. For an unnamed interface encountered there, add `interface:<canonical-type>`. Alias resolution precedes this classification: every named interface, including a generic instantiation or an alias resolving to one, uses type:, and only genuinely unnamed interfaces use interface:.
- To collect types, strip pointers and recurse through arrays, slices, maps, channels, anonymous structs, and function signatures. At a named type, record its identity (including type arguments), recurse into its type arguments, and stop: do not traverse its underlying fields/methods. Type parameters contribute no dependency and their constraints are not expanded. Primitive builtin types and builtin functions contribute no type identity. The predeclared named interface error contributes type:error to the inventory; an unnamed empty interface contributes interface:interface{} consistently whether spelled any or interface{}. Both are universal plumbing and do not contribute to the scored collaborator set. Named application interfaces and nonempty anonymous interfaces remain scored.
- Exclude the method's receiver named type (all its instantiations). Exclude every unexported named type from the declaration's own package, regardless of which package files reference it. Package-private type dispersion is measured separately and never changes function dependency fan-out.
- The inventory records both package:pkg and type:pkg.Client. The scored set excludes package:pkg when at least one included named type is owned by that package, using the resolved type object’s package identity (including aliases and generic instantiations), rather than parsing canonical strings. Package-only operations remain scored. Types inherited from called signatures remain included, except for the universal plumbing above. Deduplicate each identity across all sites. Two values of one interface type contribute one identity. Inferred local types contribute only when used in the listed operations; an unused local declaration contributes its explicit type syntax, if any. Include nested literal bodies, but never follow a callee's body for ordinary dependency metrics.

Dependency source sites are defined as follows: foreign package object references use the object's identifier range (for a member selection, the selected identifier); explicit type syntax uses the complete type-expression range; callee-signature and call-result types use the complete CallExpr range; argument types use each argument-expression range; construction, conversion, assertion, and member receiver/selected-member types use the complete corresponding expression range. Traverse each of these operations, including nested operations, once. At each designated range emit one receipt per inventoried dependency identity, regardless of how many roles or recursive type-collection paths yield that identity there. Distinct ranges, including overlapping ranges, remain separate sites. Receipts retain every site contributing an included identity; exclusions of types do not exclude independently referenced external package identities. Receipts for scored identities use kind dependency; retained receipts for unscored identities use kind dependency-inventory. Excessive Dependencies cases expose the scored dependency-set as a clue, so the failing count can be reconciled independently of the larger inventory. Helper overlap uses exactly the scored dependency sets; Cosmetic Extraction retains both kinds of receipts.

**Private-type dispersion:** This is a type-level advisory metric, separate from function fan-out. For each unexported named type declared in an included non-test file, count the distinct included non-test production files containing either its definition or a reference to that type. The defining file counts toward the span; `*_test.go` files do not. When the span is > `private-type-files` (default 3), emit warning code `private-type-dispersion` anchored at the type definition. Also count direct field selections whose receiver's immediate named type is that private type and whose selection occurs outside the defining file; include that cross-file field-access count and the sorted production-file list in the warning message. This warning does not create a case, verdict, suppression target, or CI failure. Moving a private type reference between files may change this dispersion warning but MUST NOT change any function's dependency count.

## Smell rules

Each rule's guidance is the deterministic template below plus the rule's misfactorings, and each case may add failures (see Case). A rule's leads stay generic and are never tailored to one finding.

### Rule scope

One check decides whether a file's declarations take part in a rule. A file in an excluded or generated file never takes part. A file in the **composition root** takes part only in `prose-comment`, `duplicate-code`, `forwarding-function`, `struct-literal-layout`, and `swappable-parameters`. The composition root is every package named `main` and every package whose import path has a segment exactly equal to `cmd`, so `example.com/app/cmd/tool/wiring` is in it and `example.com/app/cmdline` is not. Composition-root declarations are not occurrences for Data Clump or sites for Repeated Variant Decision or Selection + Use Coupling. SK-001 records the decision.

### Long Function

Trigger when counted source lines > `function-lines` (default 10). Leads must emphasize cohesive responsibilities and ownership. Avoid guidance must explicitly reject arbitrary helper extraction solely to reduce lines. A function whose body is a single `return` of one composite literal, possibly parenthesized, is skipped (SK-002).

### Long Parameter List

Trigger when parameters > `parameters` (default 4). Lead toward missing domain/parameter objects or responsibility boundaries.

### Swappable parameters

The `swappable-parameters` rule warns when a declaration has two or more parameters with the same Go type, regardless of the total parameter count. It applies in composition roots and uses the ordinary production-file exclusions. It does not identify where a function came from or use Git history to decide a verdict. A helper extracted from duplicate code is covered on the next analysis like any other declaration.

Groups use Go type identity within the signature. Type aliases share the identity of their target. Distinct defined types and distinct type parameters stay separate. Anonymous struct fields and interface methods retain package identity for unexported members. A variadic `...T` parameter has type `[]T` and can group with another `[]T` parameter; its elements do not group with a `T` parameter. The receiver does not participate.

Each group adds one LC-4 failure, in order of the group's first parameter. Its `Ask` is fixed: `Can two arguments of the same type be passed in each other's place?` `Source` is the signature, from `func` through its results. `Quote` lists the group's parameters as `name type`, joined by commas, with the type as written for the group's first parameter; an unnamed or blank parameter is named `_N` by position. `Cure` is `Introduce Parameter Object, or a named type per role.` A parameter list whose types are all distinct carries no failure. The receiver is not a parameter.

LC-4 belongs only to the standalone case. Long Parameter List still reports its count but carries no duplicate LC-4 failure. The standalone identity and warning survive crossing the long-list threshold. Store `swappable-parameter-pairs` as the first limited clue with limit zero and operator `>`; a group of size n contributes n*(n-1)/2 pairs. Existing PR comparison reports a new case or a greater pair count. Replacing one pair with another while retaining the same total is unchanged under that comparison.

A same-type pair indicates an opportunity for argument confusion, not proof of incorrect behavior. A symmetric function such as `Max(a, b int)` may keep its signature with a justified `columbo:ignore swappable-parameters -- ...` directive. Warn is the default; fail and off remain configurable. This warning adds no stage gate and performs no automatic rewrite.

### High Cognitive Complexity

Trigger when complexity > `cognitive-complexity` (default 7). Lead toward simplifying decision structure, clarifying early returns, or meaningful variant abstractions.

### Excessive Dependencies

A case exists only when at least one of three checks fails, outside the composition root; there is no count trigger. Each failing check contributes one ordered failure (`case_failures`) whose source is the first failing site in source order, whose quote is that site's text (its first physical line, trimmed), and whose ask and cure are the literal strings below. Checks run in the order listed. Do not recommend a facade whose only purpose is hiding a dependency.

| Check | Ask | Fails on | Source kind | Cure |
|---|---|---|---|---|
| LC-1 | Is the collaborator received rather than built? | In the body, a composite literal (optionally behind `&`), a `new(T)` call, or a call to a package-level function whose first result is `T` or `*T`, where `T` is a named non-interface type with more pointer-receiver than value-receiver methods, is not the receiver type or a result type of the declaration, and is either declared in another package of the invocation module or is an I/O type built outside an adapter package. | `construction` | Inject Dependency. |
| LC-2 | Does this unit depend on an interface rather than a concrete I/O type? | Outside adapter packages, a parameter whose type is a concrete I/O type, or a field of the method's receiver struct, selected in the body directly or through a promoted member, whose type is a concrete I/O type. A receiver field is quoted at its struct field declaration. | `parameter`, `receiver-field` | Declare an interface in this package listing only the methods called. |
| HC-1 | Does this adapter only move data, leaving decisions to its caller? | Inside an adapter package, in a declaration that calls a method on an I/O type declared outside its own package, an `if` condition, `switch` tag or tagless `case` expression that reads a value that arrived from outside the adapter. | `condition` | Move the decision to the caller and pass the result. |

**I/O types.** The built-in I/O set is a table of package globs and type names: `database/sql` `DB`, `Conn`, `Tx`, `Stmt`, `Rows`, `Row`; `net/http` `Client`, `Server`, `Transport`; `os` `File`; and `Conn`, `Pool`, `PgConn`, `Tx`, `Rows`, `Row` under `github.com/jackc/pgx/**`. Pointers and aliases resolve to their named type. A first-party package among the selected packages or their transitively loaded imports is an **adapter** when it declares a named struct type with a field of a built-in I/O type. The `adapter-packages` configuration key replaces this inference when present. A named type with at least one method declared in an adapter package is also an I/O type; a method-less record declared there is data. An I/O type is **concrete** when it is not an interface. The set and the inference are first guesses to calibrate against pilot fixtures (issue #107, open item 1).

Adapter configuration snapshots preserve whether `adapter-packages` was supplied, including an explicit empty list, and store configured patterns in their original order in `source_config_adapters` and `source_config_adapter_patterns`.

**Values from outside an adapter.** Parameters (not the receiver), results of `time.Now`, `time.Since` and `time.Until`, results of method calls on an I/O type declared outside the adapter's own package (excluding calls on the receiver itself), and variables whose address is passed to such a call (a row scan), propagated through assignments, `var` initializers and `range` clauses to a fixed point. Within a condition, error-valued expressions, comparisons with `nil`, and method calls on I/O types (cursor plumbing such as `rows.Next()`) are not reads. Loop conditions are not branch conditions.

Dependency origin evidence is descriptive and never triggers a case. An Excessive Dependencies case retains `dependency-set` and adds sorted, nonempty list clues `dependency-use-declared`, `dependency-use-constructed`, `dependency-use-asserted`, `dependency-use-signature`, `dependency-use-supplied`, `dependency-use-consumed`, `dependency-use-discarded`, `dependency-use-receiver`, `dependency-use-value`, and `dependency-use-package` where present. Each list contains scored identities and links to the physical receipts showing that origin. Explicit type syntax (declared), composite literals (constructed), type assertions (asserted), callable signatures, supplied argument expressions, consumed call results, discarded call results, selector receivers, selected field values, and package references are distinguished. The existing type normalization and recursive collection policy applies to each expression; these labels describe source use, not runtime behavior or data flow. A result bound to a variable is consumed even if a later statement ignores that variable. Origins may overlap; they must never be summed to reconstruct the score.

`dependency-use-signature-only` contains scored identities occurring through signatures with no other observed origin in the declaration. A result discarded through `_`, an expression statement, `go`, or `defer` is labeled discarded, not consumed; mixed tuple assignments classify each result separately. Parentheses do not alter classification. Types present in optional variadic parameters are still scored even when no option is supplied; a discarded result is still scored. Origin collection must not introduce identities absent from the existing scoring policy, including results hidden behind named callable types. Universal plumbing and unscored package inventory remain outside the scored origin lists. The compact terminal summary retains its numeric metrics; SQLite list clues/support links and GitHub finding annotations expose the detailed origin breakdown. Old snapshots with no origin clues remain readable.

### Feature Envy

Count each field/method selector once; a method invocation contributes its selector, not an additional call increment. Method values count one selector; method expressions on a type do not access a value and count zero. Promoted selections count once, not once per implicit embedding step. Package-qualified identifiers are not receiver accesses.

A receiver value is identified lexically by a variable object and an optional field path. Its output key is "<qualified-symbol>:<variable-name>@<physical-declaration-byte-offset>" followed by each selected field name as ".<field>"; distinguish shadowed variables by declaration offset. Strip parentheses, address-taking, and dereference syntax. Do not propagate aliases or assignments: x and y remain distinct even after y := x; reassignment does not split x. For a selector x.Child.Name, attribute Child to x, and Name to x.Child. Repeated identical field paths share a group. Values rooted in indexing, calls, conversions, assertions, or other expressions have no stable value key and do not contribute. Only groups whose immediate static type, after pointer stripping and alias resolution, is named qualify; named interfaces qualify, unnamed interfaces/composites do not.

Own accesses are selections directly attributed to the declared receiver variable. Its field-path values are foreign groups if their immediate type qualifies. A function without a receiver is evaluated the same way with zero own accesses, so moving a body onto a receiver it never reads cannot change the verdict, and leaving envious code as a free function does not hide it. Skip nested function-literal bodies. A foreign group triggers at >= feature-envy-foreign-accesses AND >= feature-envy-ratio times own accesses. Zero own accesses satisfies the ratio once the foreign minimum is met. Produce one case containing every qualifying group, sorted by first access position then canonical expression string; do not choose only the largest group. Provide every contributing selector range and separate counts for own and each qualifying foreign group.

A triggered declaration is a **field mapper**, and produces no case, when it only copies input fields into one struct value it builds (SK-004). Inputs are the receiver and parameters; an input field is a field selection rooted at an input, read through any pointer dereference. The body must be a sequence of local assignments, local `var` declarations, `x.F = v` assignments to the fresh local value returned by the function, and `if` statements whose condition compares one input field with `nil` and whose branches hold only those statements; it must end in `return` of one value that is a struct composite literal, optionally behind `&`, or a local assigned exactly once from one. Every output (each literal element and each later `x.F = v` value) must read at most one input field, counting the fields named by enclosing nil checks, and be built only from constants, `nil`, composite literals of such values, input-field reads, locals holding such values, conversions, method calls, and calls to declared functions. Any other output shape, or an output reading two or more input fields, keeps the case. When the first output that keeps the case itself reads two or more distinct input fields, that expression becomes the case's first failure: check `HC-2`, ask "Does the value that holds this data make this decision?", its source range, its text collapsed to one trimmed line as the quote, and a cure for each named type that declares those fields. A type declared in the deciding package gets "Move Function onto" that type. A foreign type gets "Introduce Local Extension", then "Move Function onto that local type", because Go cannot add methods to a foreign type. Alternatives are joined with "or"; an unnamed owner gets plain "Move Function".

The ownership lead depends on where each qualifying group's named type is declared. A type declared in the subject's package gets the move-toward-owner lead. A type declared in another package, or a predeclared type, gets the wrap-or-narrow lead instead, because Go cannot add methods to it. A case with both kinds carries both leads. Qualification and verdict never depend on where the type lives.

### Data Clump

Within each source package import path, consider finding-subject declarations' parameter multisets, function-literal variables included, and package-level named struct type declarations' field multisets; each is an occurrence, and its parameters or fields are its members. Type aliases and blank-named types are not struct type declarations. An element is a member's loose name with its canonical type, so a shared name with a different type, or a shared type under a different name, does not match. The loose name is the name with a trailing "ID" or "Id" trimmed when it follows a lowercase letter or digit, then lowercased, so orgID, orgId and org share the loose name org, while id, avoid, uuid and UUID keep their own. Receivers, unnamed and blank parameters, embedded and blank fields, and context.Context members do not contribute; they say nothing about which values travel together. A member whose type is an interface after resolving aliases, and is not a type parameter, uses the literal type part "interface", so members with the same loose name match whenever both are interfaces, while an interface and a concrete type never match. Each declaration location is one distinct occurrence even if signatures are identical; exclude test files and excluded/generated declarations, and include bodyless declarations. A struct declaration with at least one field, every field (embedded fields included) carrying a `json` struct tag, is a wire contract and is not an occurrence (SK-003); a field tagged only for another encoding keeps the struct an occurrence.

Use the canonical type normalization in Metric definitions. For multiset M, support S(M) consists of declarations containing at least M's multiplicity of every element. It qualifies when |M| >= data-clump-size and |S(M)| >= data-clump-occurrences. Candidates are closed multisets: M is a candidate only if no strict multiset superset N has S(N) = S(M). Report a qualifying candidate M only if no other qualifying candidate is a strict sub-multiset of M. Nested qualifying candidates always overlap, because a superset's support is contained in its subset's, so they are one clump family; the reported minimal candidate names the shared core and its support already lists every site of every superset. Thus {A,B,C} in four declarations and {A,B,C,D} in three produces one case over {A,B,C} with four supporting declarations when the minimum support is three, and {A,B,C} with identical support to {A,B,C,D} produces one case over {A,B,C,D}.

A member's type is primitive when it is a predeclared basic type after resolving aliases, or a pointer, slice, array or map built only from primitive types; a named type, even one with a basic underlying type, is not primitive. A case whose every element is primitive carries the primitive-clump lead in the guidance table. Qualification never depends on it.

A case is anchored to its earliest supporting declaration by module-relative file path, physical line, then column. Use that declaration's qualified symbol and full range. Secondary key is a compact JSON array of sorted element keys, each "<loose name> <type part>", where the type part is the canonical type or "interface". A struct anchor's range is its type spec, from the type name to the end of the struct type. Receipts include every supporting declaration and its matching parameter-field or struct-field ranges; select the first matching members in declaration order when a signature contains excess multiplicity. Elements, occurrences, and evidence are deterministically ordered.

### Cosmetic Extraction

Detect private helper decomposition by its structural conditions, not inferred author intent. CE-001 applies during dogfooding.

A candidate is a named unexported function or method with a body in an included selected-package file. It must have exactly one statically resolved call site in the reference universe and no first-class references. Resolve direct calls to function objects, concrete method selections/expressions, and generic instantiations to their origin declarations. Calls through variables and interface dispatch are not static calls. A reference to the function/method object outside the callee expression of such a direct call is a first-class reference and disqualifies it. Count go/defer calls and calls within literals as call sites, but those sites are not cluster calls. Excluded-file callers therefore can disqualify an otherwise single-use helper.

For methods, use the receiver instantiation at the candidate's unique statically resolved call site, including a method-expression call. Apply its type arguments to the receiver and method signature; type arguments that remain caller type parameters retain their actual constraints. Exclude the candidate if that receiver type or its pointer implements any interface type in the known interface universe and that interface method set contains the method's name/signature after this substitution. Use interfaces as represented in that universe, including observed instantiations; do not enumerate hypothetical receiver or interface instantiations. Merely sharing a method name is insufficient. Same-package and known-interface scope are defined under CLI. For each analyzed parent, discover clusters in its own body and in every declaration reachable through candidate edges, visiting each declaration once and stopping at already visited declarations. Every member helper must be reachable from that parent through candidate edges. Cluster ownership is the declaration physically containing its statement list. Forwarding uses that owner's inputs, without ancestor substitution. A parent may itself be a candidate and receive its own case; the same physical cluster may consequently appear in several parents' cases, each evaluated against that parent's own expanded metrics.

For each direct cluster call, P is the set of the immediate caller's parameter-variable objects plus its receiver variable, omitting blank identifiers. H is the subset of P used unchanged as call arguments or as the method receiver. Ignore parentheses; do not treat dereference, address-taking, conversions, fields, arithmetic, or other derived expressions as unchanged forwarding. Repeated arguments count once. A method-expression receiver argument is counted like any other argument. Overlap is |H|/|P|, or 0 if P is empty. No interprocedural substitution is used for this ratio. Record P and H explicitly using the same variable keys as Feature Envy, with no field suffix.

Form clusters separately in each lexical statement list (function body, block, case, or communication clause). Scan each immediate statement's calls in source-position order, skipping nested statement lists, which are analyzed separately, and function-literal bodies, which are never analyzed for clusters. Do not discover clusters in child statement lists inside a literal. Literal calls still participate in helper eligibility and ordinary/expanded metrics as specified. A control statement (if/for/range/switch/type-switch/select), labeled statement, go/defer, return, branch, or empty statement ends the current sequence; analyze its child statement lists separately. An explicit nested block that is itself a statement is transparent: its statements continue the surrounding sequence, so wrapping helper calls in bare blocks cannot split a cluster, while control statements inside it still end the sequence. Consequently opposite branches and loop bodies never join a surrounding sequence. Return/go/defer calls cannot be cluster members. Assignments, local declarations, sends, increments, and expression statements do not by themselves break a sequence.

Every synchronous direct candidate call encountered in the remaining statements is a member. Every other call breaks the sequence, except calls to Go builtins, the package functions in log (Print/Printf/Println/Fatal/Fatalf/Fatalln/Panic/Panicf/Panicln), log/slog (Debug/DebugContext/Info/InfoContext/Warn/WarnContext/Error/ErrorContext/Log/LogAttrs), and fmt.Errorf. Recognize these by resolved package path/object, not spelling; errors.New, logger methods, custom loggers, and third-party wrappers are not exceptions. Type conversions are not calls for sequence formation. Exception calls do not contribute helper count or overlap. Nested calls are ordered by their call-expression starting position; this is lexical analysis, not runtime evaluation order.

A cluster is a maximal uninterrupted sequence of candidate calls in one statement list. Do not search subsequences or arbitrary subsets. Require at least cosmetic-min-helpers distinct helpers. Compute the arithmetic mean of members' forwarding overlaps and of all unordered distinct helper pairs' dependency Jaccard overlaps; two empty dependency sets have overlap 0. Use unrounded values for comparison; the compact summary displays overlap values with six fractional digits and SQLite stores numerically rounded report values without requiring trailing zeroes.

Trigger when at least one cluster meets both overlap thresholds and expansion of the parent exceeds function-lines or cognitive-complexity. Threshold violation is independent of those smells' severity. Expand all reachable candidate call sites in the parent, not only cluster members. Produce one case per parent with every qualifying cluster and its member order, P/H sets, dependency sets, pairwise/mean overlaps, and original/expanded metrics. Virtual metrics do not independently trigger other smells. Weak names are not an additional clue in v1; they never influence enforcement.

### Forwarding Function

The `forwarding-function` rule reports a declaration whose body consists of exactly one `return f(...)` or `f(...)` statement. The call must resolve to a declared function or method, including an interface method. Its receiver followed by its arguments must be the declaration's receiver followed by all its parameters, each exactly once, in that order. Object identity determines the match; parentheses do not matter. Method-expression receiver arguments participate in the same sequence. Zero-input wrappers and generic calls qualify. A variadic declaration qualifies only when its target is variadic and its final slice is forwarded with `...`. Fixed-to-variadic and variadic-to-fixed adapters do not qualify.

Conversions, builtins, calls through function variables, reordered or duplicated inputs, constants, derived expressions, and field delegation do not qualify. Promoted methods also count as field delegation. Direct recursion, `init` functions, the entry-point `main` function in package `main`, and blank-named declarations are excluded. Ordinary methods named `main` or `init`, and a function named `main` in a library package, are not entry points. Existing production-source, generated-file, and exclusion rules apply. The rule also runs in composition roots because the extra forwarding boundary is independent of metric size.

Each case contains check `FF-1`, a physical call receipt, and a single-line call quote. Its cure is Inline Function: redirect callers before removing the declaration. Exported declarations, interface implementations, and declarations referenced as function or method values still report. The guidance requires checking their contracts and method-value receiver evaluation before editing. A required compatibility or interface boundary uses the existing justified `columbo:ignore forwarding-function -- ...` suppression. This rule does not rewrite code or prove that deleting an API is safe.

The default severity is `warn` during dogfooding; `fail` and `off` use the existing severity contract. Findings remain in SQLite and advisory pull request feedback in staged mode, without adding a stage gate. The all-rule diagnostic summary and Checks publisher include them normally. Snapshot schema 11 extends the accepted case smells; readers preserve the exact schema-9 and schema-10 definitions when opening older snapshots.

## Virtual inlining

Virtual inlining is a structural analysis model, not a semantics-preserving source transformation. Do not compile synthetic expanded code, rewrite returns, substitute parameter expressions, or model execution counts. This definition replaces the conceptual phrase "equivalent expanded control flow."

Expand every statically resolved candidate call, including expression calls and go/defer sites, recursively. Maintain a declaration stack beginning with the parent. At a non-candidate or a callee already on the stack, retain the call unexpanded. Each syntactic site contributes once regardless of loops or dynamic execution. Calls inside nested literals contribute at that literal's existing metric depth.

**Expanded lines:** Represent a body's counted tokens as line buckets keyed by physical source line. Process original child argument/callee expressions first. For each expandable call, remove its own callee/argument syntax tokens from its original buckets, retaining any tokens belonging to nested calls handled separately. Insert a fresh copy of the recursively expanded callee body's line buckets. Each expansion copy has a distinct identity so lines from different helpers or calls cannot coalesce. Retain original caller buckets that still have counted tokens; discard empty buckets. An empty helper contributes zero buckets. Non-call surrounding syntax such as assignment targets/operators, return, or a second nonexpanded call retains its original bucket. At a cutoff keep all remaining call tokens. Count the final buckets. No signature, parameter binding, or synthetic result assignment adds lines.

Examples: a standalone helper() with a three-line expanded body contributes 3 lines; x := helper() contributes 1 surrounding line plus 3; a(); b() with expanded bodies of 2 and 3 lines contributes 5 if no surrounding counted token remains. Inline helper argument expressions are counted only as original nested call contributions or retained call syntax at a cutoff; the callee parameter uses are already in its own body. Source receipts identify the original call and copied-body contributors, not invented physical line numbers.

**Expanded complexity:** Use the pinned visitor with one interception rule. At an expandable CallExpr, first visit its callee and arguments using the pinned traversal at the current nesting depth, then visit the callee body's statements at that same depth with a fresh logical-operator/else-node bookkeeping context and that callee's declaration name as the direct-recursion context. Do not add a function-literal nesting level or a call increment. Restore the caller context after the visit. Enclosing control statements, expression traversal, and literal nesting follow the pinned visitor unchanged. Each expanded helper's returns/results/go/defer receive only their ordinary visitor treatment; they never terminate the caller's traversal. At a cutoff use the unmodified visitor's treatment of the retained call under the current declaration's recursion context. No mutual-recursion increment is added.

For example, an if in a helper called at nesting depth 2 contributes 3. Calling that helper from an if condition uses the visitor's condition depth; calling it from the if body uses the body's incremented depth. Retain the full expansion trace and complexity contributions as receipts, using the copy identities and increment aggregation defined under Output.
 
## Git history

History is optional provenance evidence, never evidence of architectural intent and never a verdict input. For the invocation module's enclosing worktree, enumerate commits reachable from HEAD and order by descending committer timestamp, then ascending full commit hash. Metadata enumeration may cover all reachable commits; inspect changed-path/content evidence for only the first max-commits entries. Shallow history is the locally reachable set; do not fetch.

For each inspected commit, list changed paths against its first parent (or the empty tree for a root commit), with rename detection disabled. Associate a commit with a case if a changed path exactly matches any of the case's source-receipt files, translated from module-relative to worktree-relative paths. This is file provenance, not symbol tracking. Record full commit hash, integer Unix committer timestamp, and matching module-relative files sorted lexically. Include every matching inspected commit, in the specified commit order. No prior metric calculation, extraction attribution, rename tracking, author data, or commit message is required. Dirty/untracked source is analyzed as present; provenance still refers to HEAD history and does not claim to explain those changes.

When disabled, do not access Git and emit no history warning or receipts. If Git is unavailable, no enclosing worktree/HEAD exists, or any required history operation fails, discard all collected history receipts and continue static analysis with exactly one history-unavailable warning. It appears on stderr and in the stored `warnings` table and compact summary. No history error exits 2. Record the generic deterministic message "Git history unavailable; static analysis completed without history evidence." Do not include volatile OS error text in the analysis document.

## Struct literal layout

`struct-literal-layout` warns by default. It reports a struct literal with at least two named fields when a field shares a physical line with another field or with an opening or closing brace (SL-1), or when field names are not in alphabetical Unicode code point order (SL-2). Compare each field's start line with the previous field expression's final line, so a multiline expression cannot share its closing line with the next field. Line length does not matter.

Resolve keyed field names to actual struct fields through Go type information. Include aliases, generic instantiations, type parameters constrained to struct types, anonymous structs and nested literals with an omitted type. Traverse nested literals, function signatures and bodies once. Single-field and unkeyed structs stay unchanged. Maps and slices have no layout policy of their own, but struct literals inside them are checked. Composition roots, package variable initializers and type expressions, constant expressions, type declarations and table-shaped literals in production files are included. Actual `_test.go` files remain outside Columbo's existing production-source loading contract.

The cure for SL-1 is to put fields and braces on separate lines while preserving field evaluation order and the enclosing call's argument layout. SL-2 recommends sorting only when every value is visibly independent: literals, identifiers, function literals, parentheses, unary `+`, `-`, `^`, `!`, and binary expressions composed of these except division, remainder, shifts, equality and inequality. Equality is conservative because comparing interfaces can panic on dynamically uncomparable values. Other expressions receive an explicit instruction to preserve evaluation order and not reorder the values. This intentionally treats calls, receives, selectors, indexing and other possibly effectful or panicking expressions conservatively. A justified suppression records intentional ordering. There is no automatic fixer.

Group findings into one case per enclosing function, method, direct function-literal variable, or package variable, constant or type specification. Each bad literal supplies a source receipt and one failure per violated check. Package declaration cases have real declaration evidence. Existing struct-type owners share that evidence instead of creating a duplicate declaration. A mixed specification keeps its ordinary initializers and explicit type in that specification's case and its direct function literals in their existing function subjects. A single function-literal variable shares one case for its explicit type and function body, including when its name is blank. Warnings do not introduce a new staged gate.

## Case identity and ordering

Canonical identity is UTF-8:
`<smell-id>|<module-relative-file>|<qualified-symbol>|<secondary-key>`.

Smell IDs are the seven severity keys. File paths are cleaned module-relative slash paths. Qualified symbols are full package import path plus "." plus function name; methods use "<package>.(<receiver>).<method>" with receiver as local declared type name, prefixed "*" for pointer receiver, omitting receiver type arguments. Multiple init declarations use init#N, with N starting at 1 in declaration order within the anchor file. Blank-named functions use _#N, with a separate N starting at 1 in physical declaration order within each file. A function-literal variable subject uses the same format as a function, "<package>.<variable>", and a blank-named one shares the _#N sequence with blank-named functions in that file. A struct type declaration uses "<package>.<TypeName>". Data Clump uses its anchor declaration's symbol. A package variable or constant specification uses its comma-separated names after the package prefix; type specifications use their type name. Blank names use `_#varN`, `_#constN` or `_#typeN`, where N is the one-based specification ordinal of that kind within the file, to distinguish declarations without source line or byte offsets.

Data Clump's secondary key is the compact JSON array specified in its rule; all others use the empty string. No source line, thresholds, severity, history, suppression, or review metadata enters identity. Displayed ID is C- plus the first 10 lowercase SHA-256 hexadecimal characters. Before joining identity fields with "|", percent-escape literal %, |, CR and LF in each field as %25, %7C, %0D and %0A respectively. A collision between unequal canonical identities exits 2 rather than silently merging cases.

Use the declaration's physical start line and final token's physical line for the primary range (full declaration including signature, excluding preceding comments). Sort cases, including suppressed cases, by file path, start line, smell ID, then case ID. Source evidence sorts by file, start line, end line, start_offset, end_offset, kind, compact JSON encoding of detail. Aggregate complexity events as defined under Output before sorting and removing exact duplicates; expansion_sites participates in this encoding so distinct expansion copies cannot be deduplicated together. When internal disambiguation needs a declaration position use physical byte offset, not line remapping.

## Suppressions

Only source suppressions exist:
```go
// columbo:ignore <smell-id> -- <justification>
```

Recognize line comments whose text after "//" and optional horizontal whitespace begins "columbo:ignore". Parse exactly one known smell ID, whitespace, "--", whitespace, and a nonempty justification containing at least 10 non-whitespace Unicode characters. Trim outer whitespace in stored justification. Any other recognized directive syntax is fatal, including Data Clump directives. Block-comment text is not directive syntax.

A directive must be in the ast.FuncDecl.Doc comment group of an included named function/method declaration, including bodyless declarations, or in the doc comment group of an included function-literal variable subject whose spec declares exactly one name. For an ungrouped `var` that group is the declaration's doc comment; inside a grouped `var (...)` it is the spec's own doc comment. Other comments in the same group may intervene; a blank line breaking the doc group prevents attachment and makes the recognized directive fatal. For `struct-literal-layout` only, a directive may also attach to a package variable, constant or type specification with an expression or type, including a multi-name value specification: use the ungrouped declaration doc or the grouped specification doc. It suppresses that specification's layout case, not separate function-literal subjects in a mixed specification. Directives for other smells attached to these nonfunction declarations remain invalid. Directives attached to unsupported declarations or multi-name function-literal-only specs, the doc comment of a grouped `var (...)` declaration, interface members, or no declaration are fatal. A declaration may have directives for different smells; duplicate declaration/smell directives are fatal. Validate included-file directives before emitting any analysis output, even if the smell is off. Ignore excluded-file directives entirely.

A valid directive applies to the case with that primary declaration and smell. Keep that case and its original WARN/FAIL verdict, set suppressed=true, and exclude it from failed/warned totals and CI failure. Count it once in suppressed. Keep its evidence, history and applicable dogfooding notes. A valid directive with no matching case (including disabled smells) is unused and produces one warning; it does not fail. A directive cannot suppress a case merely because its declaration appears as a secondary receipt. Directive syntax uses spaces/tabs as separators; a directive may not span comments or lines. Suppression warnings and validation are unaffected by whether history is enabled.

## Output

### GitHub Checks publisher

A separate repository-root composite action consumes a completed SQLite snapshot read-only using Python standard-library SQLite and the documented schema. This is an external integration adapter, not a parallel analyzer, general JSON export or alternate report source. The analyzer does not receive credentials or call GitHub. The publishing job requires `checks: write`; its default credential is the workflow token. Target the PR head SHA, not the synthetic merge SHA, and link the workflow with its retained full evidence. Create a distinct `Columbo findings` check. Default annotations identify active-stage issues and their stored source locations; explicit `staged: false` publishes all unsuppressed cases in canonical stored order. Submit at most 50 annotations per Checks API request. The final batch completes the check only after all earlier batches succeed. All-rule case annotations include case identity, physical file/range, stored FAIL/WARN severity, why/diagnosis, numeric metrics and comparisons, policy notes/prompts and leads/avoid guidance. Located analysis warnings also receive warning annotations; unlocated warnings remain in the check summary and report. Suppressed cases do not receive annotations. Truncate API text only at documented UTF-8 byte limits with an explicit reference to the full SQLite artifact.

The action defaults to the same staged gate as the CLI. Stored stage outcomes determine the check conclusion; explicit `staged: false` instead reconciles analyzer exits 0/1 against stored failure totals. Exit 2 creates a failure check without consuming an earlier snapshot. The workflow retains the original analyzer exit status, and publisher errors separately fail the job. Do not blindly retry annotation appends after ambiguous network failure. Best-effort mark a partially published check as failed; retain expected and confirmed counts, check identity, head SHA and analyzer exit code as publication metadata. A fresh workflow attempt creates a fresh check, rather than appending duplicates to an earlier attempt. Reject missing/corrupt/incompatible snapshots before reporting successful analysis. Regression tests cover actual all-seven evidence, policy/guidance preservation, WARN/suppression handling, 0/1/50/51/155 annotation batches, partial publication, API permission errors, stale-report prevention and text limits. The repository-root composite action owns Go setup, building the analyzer from the action revision, analysis of all Go packages, Checks API publishing, artifact retention, and final exit enforcement. The consumer checks out its repository and grants checks write permission. By default use the consumer module go.mod for Go setup. Optional inputs select working directory, configuration, Go version, artifact name, and check identity. Use a fresh evidence directory per invocation; preserve analysis exit 0/1/2 and build failure as exit 2. Publish and retain evidence before enforcing failing analysis; publisher and artifact failures also fail the job. Do not continue after cancellation. Pinning the action pins both analyzer and publisher; main follows both together.

### Pull request feedback

Pull request feedback is an opt-in, advisory adapter, separate from the gate. With `feedback: true` on a `pull_request` event, the action analyzes the appropriate base commit and comments on the pull request so reviewers can judge each finding with a reaction. It never changes the check's conclusion or annotations or the job's result; its failures become workflow warnings. The analyzer still receives no credentials and does not call GitHub. The comment publisher is a standard-library script beside the Checks publisher that reads both snapshots read-only.

- **Scope.** For GitHub's synthetic merge checkout, when its second parent matches the pull request head, the action compares against its first parent (the updated base tip); a direct head checkout uses the event's base SHA. It fetches the selected base by SHA and analyzes it in a temporary worktree with the analyzer built for the head and the head's configuration, so a pull request that tightens a threshold does not make existing cases look new. A head case is introduced when its ID is absent at base. It is made worse when both runs record a first limited clue of the same kind and the head's value is further past its limit. Only unsuppressed introduced or worsened cases receive comments, from every rule regardless of staged mode. Existing cases in untouched code stay silent.
- **Base unavailable.** If the base cannot be fetched, checked out, or analyzed with exit 0 or 1, nothing is posted and the check summary leads with a warning. Head analysis exit 2 also posts nothing.
- **One comment per case.** Each case keeps exactly one finding comment for the life of the pull request, found again through a hidden marker carrying its case ID and state. The comment anchors on the first added line among the case's failures, then inside its source receipts, then its primary range. A case with failures but none on an added line anchors on its primary declaration, such as a prose-comment case's package clause, when that file changed. Otherwise it is a file-level comment on a changed file the case touches; otherwise it goes in the pull request conversation. GitHub refuses a line its diff does not show, and the comment then drops to file level. A changed finding edits its comment in place, so reactions survive. When a case is no longer reported, its thread gets a reply naming the commit and is resolved, not deleted. If the case returns, the same thread is reopened. Resolving and reopening threads is best-effort: GitHub refuses it to a workflow token without `contents: write`, and then the reply still lands, with a warning, and the marker records that resolution is still owed. A later run with the permission resolves the thread without replying again. A thread a reviewer reopens after Columbo resolved it stays open. Running again on the same commit writes nothing.
- **Message order.** A finding comment opens with the marker, the `**Columbo: <smell>** in <symbol> (<change>)` header and the verdict and case id. Then, in order: one bullet per failure, `<Ask> Line N: <quoted line>. Cure: <Cure>.` (`Lines N to M` when the failure spans lines; a failure outside the case's file names its path; a failure with `Repeats` reads `Lines N to M repeat <path> lines P to Q`); the leads under their heading; the Avoid lines, catalog first, then the rule's misfactorings; why and diagnosis; metrics; and the collapsed Evidence block. The reading note and the reaction prompt close it. A case with no failures omits the bullets and keeps the rest of the order.
- **Permissions.** Comments need `pull-requests: write`; without it the step warns and succeeds. Pull requests from forks are skipped with a warning, because their workflow token cannot comment. Writes are spaced at least one second apart.
- **Evidence.** The base snapshot, its report and exit status, and a summary of the comments created, updated, reopened and cleared are retained with the head's evidence.
- **Collection.** Reading the feedback back is a separate command, `columbo-feedback`, with its own local SQLite store ([schema](internal/feedbackdb/schema.sql)) that is never a Columbo snapshot. `collect` uses REST GET requests and a read-only GraphQL query for review thread state. Each pull request's current records and immutable observation save in one transaction. Current records converge, while observations preserve earlier evidence. All current PR commits are collected regardless of commit date. `--checkout` retains available full Git objects and pins relevant revisions in an independent bare repository. `--artifacts` downloads available Columbo-named CI artifacts. Unavailable evidence is recorded explicitly. Feedback store version 1 migrates transactionally to version 2. `status` counts current reactions and "Columbo missed:" comments per rule. The analyzer and the action never read this store.
- **Pilot analysis.** The separate advisory `pilot` command samples finding cases across reaction groups and rules, including thumbs-down and unreacted findings. An agent assesses the coupling or cohesion opportunity before receiving discussion and later revisions. Thumbs-up findings are evaluated using the team's actual changes. Only thumbs-down findings receive exploratory behavior-preserving refactorings in independent checkouts. Mixed, unreacted and other reaction groups also use actual changes only. An absent experiment is recorded as not applicable. Earlier pilot plans require a new output directory so results from the previous policy are not silently reused. The runner executes the same configured validation commands before and after, scoping the default `go test` to the packages affected by the trial's changes unless `--full-tests` is given, runs independent trials concurrently when `--parallel` allows, retains every attempt and analyzer snapshot, and finally requests separate evidence-backed judgments of the finding, direction, experimental change and actual team response. Passing Columbo is not a design verdict. Missing historical analysis identity requires explicit `--allow-reconstructed`. Reactions are observations, and judgments are agent assessments for human review. Trials never modify the source checkout or publish their results. The pilot is outside CI enforcement.

### One SQLite evidence snapshot

SQLite is the sole reporting source of truth. Every analysis invocation writes one self-contained snapshot; without `--output`, the destination is a fresh `columbo-<token>.sqlite` filename in the operating system temporary directory using the random-token contract under CLI and exit codes. An explicit `--output PATH` selects that exact path. Earlier snapshots are preserved. It is an immutable analysis result for read-only consumption, not an accumulating history store, server, query service, migration framework, or complete program graph. Coverage is emitted evidence plus its supporting declarations/helpers; absence from the snapshot never proves absence from the codebase. There is no JSON export, alternate reporting mode, or parallel report renderer; optional GitHub workflow commands decorate the same stored-case summary.

`report` holds one row with schema and Columbo versions; `PRAGMA user_version` matches the schema version and a dedicated Columbo application ID identifies the file. Schema version 13 adds the `swappable-parameters` smell to the cases constraint. Readers retain the exact historical schema constraints when validating older snapshots. Readers accept snapshots from schema version 9 onward; a version 9 snapshot has no `case_failures` table and reads as cases with no failures. `summary` is a SQL view counting only unsuppressed FAIL/WARN and suppressed cases respectively. Preserve every case's original WARN/FAIL verdict even when suppressed. `files` contains unique module-relative paths; `declarations` preserves qualified symbols, including init/blank identities, and physical source coordinates.

Use normalized tables for `cases`, role-bearing `case_declarations`, ordered `case_guidance`, ordered `case_failures` (with the guide check id stored so pilots can tally by check), `clues`/ordered `clue_values`, `dependencies`/`declaration_dependencies`/`dependency_receipts`, case-scoped `clusters`/`cluster_members`, `source_receipts`/both ordered expansion child tables/`clue_receipts`, `commits`/`case_history`/`case_history_files`, `suppressions`, `warnings`, and `policy_reviews`/`case_policy_reviews`. The [schema](internal/snapshotdb/schema.sql) defines the storage contract; [runnable discovery/evidence queries](docs/sqlite/) consume it. Stable evidence uses columns and child tables, not JSON payloads.

Every relationship uses a declared foreign key. Enforce primary/unique/check constraints and enable foreign keys. Case-scoped links, including clues/receipts and cluster/member/pair relationships, enforce same-case ownership. Clues carry explicit applicable declaration, cluster, and member/pair references from analysis; pair overlaps reference both members. Writers MUST NOT recover these links by parsing display subjects. `clue_receipts` contains actual established support links; merely sharing a case is insufficient. Keep original subjects for fidelity. Inventory-only dependency evidence (`dependency-inventory`) stays unscored and cannot increase dependency counts or helper overlap.

A clue value is a checked numeric-or-list alternative. Empty lists are retained as list-valued clues with no child rows, distinct from SQL NULL; list rows preserve order and repeated clump types. NULL limit/operator means no threshold comparison, not zero; numeric zero and nesting zero are values, not absence. Ordered child tables represent empty evidence lists with no rows. Optional relationships use NULL, never invented declarations or locations. Same inputs produce identical logical rows, IDs and ordinals; database bytes need not match. Queries MUST specify meaningful ordering.

Build a temporary sibling database in one transaction, validate foreign keys and integrity, close it, then publish with atomic no-clobber creation. Refuse every existing destination unchanged with exit 2, including valid Columbo snapshots, unrelated/corrupt/unsupported files, symlinks and nonregular paths. If another writer creates the destination between the initial check and publication, preserve that destination and fail with exit 2. There is no overwrite flag, automatic snapshot cleanup, registry or new publication framework. No journal/WAL sidecar is needed to deliver the completed snapshot. A failed publication preserves earlier snapshots and leaves any existing destination untouched.

### SQL-backed compact terminal summary

Only after publication, query the completed snapshot read-only to render stdout and determine the analysis exit status. Do not consume a parallel in-memory report or rerun smell rules. Default output shows ordered stage states, active-stage evidence and the active task. Explicit `--staged=false` shows each stored case, including WARN and suppressed cases, with ID, smell, qualified symbol/location, stored verdict, applicable suppression location/justification, triggering metrics/comparisons, and required policy-review IDs, literal notes and prompts. Include all warnings, totals, and the exact database path. When annotations are enabled, append escaped workflow commands derived from those same stored case summaries and warnings. Full why/diagnosis, leads/avoid, source/history receipts, and nontriggering evidence remain in SQLite. Diagnostics and existing warning notifications go to stderr. ANSI is optional only for a TTY; never emit ANSI otherwise. Check in compact-summary and logical-row goldens.

### Preserved evidence semantics

Each stored cluster preserves key, owner, file, and ordered members. The cluster key and original subjects remain strings; owner, file, and helpers also have explicit foreign keys: key is the cluster key defined below, owner is the containing declaration's qualified symbol, and file is its module-relative path. Members are child rows in lexical call-expression starting-offset order, each retaining helper (qualified symbol) and call_offset (zero-based physical byte offset integer). Sort clusters lexically by file, then numerically by their first member's call_offset. Include every qualifying cluster exactly once per parent case. This representation preserves member order independently of clue and receipt sorting.

A stored clue retains kind, original subject, typed value, limit, operator, ordinal, and explicit evidence relationships. kind/subject are strings. value is a finite number or ordered string-list child rows; list values are sorted and preserve multiplicity. limit is a finite number or null; operator is ">", ">=", or null and is null exactly when limit is null. Metric kinds are function-lines, parameters, cognitive-complexity, own-accesses, foreign-accesses, expanded-lines, expanded-complexity, helper-count, parameter-overlap, dependency-overlap. Set kinds are dependency-set, the dependency-use-* origin lists, parent-input-set, forwarded-input-set, clump-parameters. Clump support uses clump-occurrences. Parameter/clump sizes use parameters and clump-size respectively. subject is the qualified symbol, foreign variable/field path, cluster key, or cluster-qualified member/pair/mean subject defined below. Cluster key is "<file>:<first-call-byte-offset>"; pair subjects are the cluster key followed by ":" and the compact JSON array of the two sorted qualified helper symbols. Set clues have null limit/operator. For Feature Envy include the own count, each foreign count/minimum and its ratio as a parameter-free numeric clue kind foreign-own-ratio (value foreign/own; when own=0, use value 0, limit null, operator null, and the diagnosis explains the zero-own rule). For every violated threshold retain the value and comparison; complementary nonthreshold evidence uses null comparison. Each ordinary metric case includes its triggering metric; an Excessive Dependencies case has no triggering metric and carries its failing checks as failures, with `dependency-set` and the origin lists as evidence. Feature Envy includes own-accesses, every qualifying foreign-accesses and foreign-own-ratio. Data Clump includes clump-parameters, clump-size and clump-occurrences. Cosmetic Extraction includes original and expanded line/complexity metrics, helper-count per qualifying cluster, every member forwarding overlap and P/H sets, every helper dependency set, every unordered pair overlap and both cluster means. For member parameter-overlap and forwarded-input-set clues, use the cluster key followed by ":member:" and the helper's qualified symbol as subject. Each cluster's parent-input-set uses the cluster key as subject. Helper dependency-set clues use the qualified helper symbol and are emitted once per helper per case. Append ":mean" to cluster keys for mean subjects. Individual member parameter-overlap and unordered pair dependency-overlap clues have null limit/operator; only their respective cluster means use the configured overlap limit and >=. Helper-count uses cosmetic-min-helpers and >=. Whenever own accesses are nonzero, the foreign-own-ratio clue uses the configured ratio limit and >= operator. Sort clues lexically by kind, subject, then compact JSON encodings of value, limit, and operator. Internal canonical JSON encodings remain UTF-8 without HTML escaping, with no insignificant whitespace and shortest round-trippable decimal numeric encoding; object keys in canonical encodings sort lexically. These encodings preserve identity/order algorithms and do not define a reporting format. Round reported overlap/ratio values to six decimal places; compute Jaccard/forwarding ratios and their means as exact rationals and compare against the exact rational value represented by the parsed finite IEEE-754 binary64 configuration threshold, never rounded display values. Feature Envy compares foreign count against that ratio threshold times own count using the same rational comparison. Report numeric rounding uses round-to-nearest, ties-to-even.

Each stored source receipt retains kind, file, start_line, end_line, start_offset, end_offset, and the original detail evidence as columns and ordered children, plus case/ordinal and known source-declaration relationships. Offsets are zero-based physical UTF-8 byte offsets, start inclusive and end exclusive. Ordinary ranges use the corresponding syntax range. A line-bucket receipt uses the full physical line range, including its line terminator if present; its start_line=end_line remains the counted bucket's line. Complexity receipts use the token range at the pinned visitor's increment position, not the contributing node's complete range. kind is declaration, parameter, dependency, dependency-inventory, own-access, foreign-access, helper-call, or metric-contribution. Detail evidence is subject (string), value (finite number or null), nesting (nonnegative integer or null), expansion (ordered declaration references), and expansion_sites (ordered call-site rows). subject is the qualified declaration, canonical dependency identity, receiver-value key, parameter type prefixed by its zero-based expanded parameter index, or metric kind. value is the line-bucket contribution (1), complexity increment, or expanded parameter count where relevant, otherwise null. nesting is set only for complexity increments and is the pinned visitor's diagnostic nesting value, including zero for its non-nesting increments; it is not an independently reconstructed control-flow depth. Expanded increment amounts still use the visitor's actual current depth under the interception rule. expansion is the root-to-helper declaration chain for copied-body evidence, otherwise no expansion child rows. expansion_sites is the ordered root-to-copy call-site path, with each row containing file (module-relative path FK) and call_offset (zero-based physical byte offset integer). It has no child rows for original evidence and has one entry per helper expansion, one fewer than the nonempty expansion declaration chain. Append a site's identity on every expansion, including calls processed in callee/argument child expressions; preserve all entries on recursively copied evidence. This path distinguishes separate copies even when their declaration chains and source ranges coincide. For a helper-call receipt, subject is the callee qualified symbol. No source excerpt is required. Each history receipt preserves commit (full hash), committed_at (integer Unix timestamp), and that case's exact matching files (lexically sorted file associations), represented by `commits`, ordered `case_history`, and `case_history_files`. Sharing a commit does not union the matching subsets across cases. Source receipt ordinals follow Case identity and ordering; case-history ordinals follow Git history.

Required source evidence:
- all cases: primary declaration receipt;
- Long Function: each counted physical line;
- Long Parameter List: every parameter field, with expanded count;
- High Cognitive Complexity: every pinned-visitor increment accounted for, with amount/nesting;
- Excessive Dependencies: every contributing site labeled with dependency identity;
- Feature Envy: all own selectors and each qualifying foreign group's selectors;
- Data Clump: every supporting declaration and matched parameter field or struct field;
- Cosmetic Extraction: cluster calls/helper declarations, forwarding sites, all helper dependency sites, original/expanded contributing line buckets and complexity increments, with expansion call-chain annotations.
Forwarding sites use parameter receipts at the forwarded identifier range; their detail.subject is the forwarded variable key and value/nesting are null. Parameter-field detail.subject is "<zero-based-parameter-index>:<canonical-type>"; grouped fields have one receipt per expanded parameter index. Struct-field receipts use kind field and mirror parameter fields, with the zero-based field index counting embedded fields. Before duplicate removal, aggregate complexity events with identical kind, file, line/offset range, subject, diagnostic nesting, expansion, and expansion_sites into one receipt whose value is the sum of their increments. This receipt may represent several visitor events. Aggregation never crosses copy paths or different nesting values. The sums of function-lines, expanded-lines, cognitive-complexity, and expanded-complexity contribution receipts must equal their respective reported metrics; emit original and expanded metric kinds separately even if their values coincide. Line receipts use start_line=end_line for the counted physical bucket; copied buckets preserve source file/line and both expansion annotations. Do not fabricate source locations for synthetic expansion. Additional source receipts beyond these contributing sites are not emitted.

Each stored suppression retains smell, symbol, file, line, justification, applied, and nullable case_id, with an explicit file relationship. applied is boolean; case_id is the matching ID or null when unused. List all valid directives, including unused, ordered by file, line, smell. Stored warnings retain code, file, line, message: code is generated-exclusion, unused-suppression, history-unavailable, or private-type-dispersion; history uses file="" and line=0. An unused warning references its directive and has message "Unused suppression for <smell> on <symbol>." Sort warnings by code, file, line, message. All warnings belong in `warnings` and the compact terminal summary. Unused-suppression and history-unavailable warnings also appear on stderr; the former preserves the previous text-mode notification rule and the latter is always notified. History-unavailable has no file FK and retains the location sentinel (empty file, line 0).

### Deterministic guidance templates

Use these literal templates; replace {symbol} with the primary qualified symbol. Leads/avoid cells separated by ";" are separate array items. Why/diagnosis are single strings. Numeric/set details belong in clues and receipts. Do not infer domain responsibilities from names or history. Examples earlier in this document illustrate the vocabulary, not additional analysis or required domain-specific diagnoses.

| Smell | Why | Diagnosis | Leads | Avoid |
|---|---|---|---|---|
| long-function | Long functions can obscure responsibility boundaries and ownership. | {symbol} exceeds the configured source-line limit; this may indicate responsibilities that deserve separate boundaries. | Look for cohesive responsibilities with different reasons to change.; Move behavior toward the object that owns its data. | Extracting arbitrary helpers solely to reduce the line count.; Moving the same procedure into another file. |
| long-parameter-list | Many parameters can obscure which inputs belong together. | {symbol} exceeds the configured parameter limit; its inputs may represent a missing domain concept or mixed responsibilities. | Examine whether inputs form a cohesive domain object.; Separate responsibilities that require different inputs. | Bundling unrelated inputs into an opaque bag solely to reduce the count. |
| swappable-parameters | Parameters of the same type can be passed in the wrong order without a compile error. | {symbol} has parameters with the same Go type, regardless of the total parameter count. | Introduce Parameter Object when the values form one domain concept, or introduce a distinct named type for each role.; Check whether exchanging the values changes behavior before changing the API.; Keep intentional symmetric or compatibility signatures with a justified swappable-parameters suppression. | Bundling unrelated values only to remove the warning.; Renaming parameters or declaring type aliases without making their roles distinct to the compiler. |
| high-cognitive-complexity | Deep or repeated decision structures make behavior harder to follow. | {symbol} exceeds the configured cognitive-complexity limit; its decision structure may need simplification. | Clarify early exits and simplify nested decisions.; Examine whether variants deserve meaningful abstractions. | Moving the same decision tree into trivial helpers solely to hide its score. |
| excessive-dependencies | A unit that builds its collaborators, holds a concrete I/O type, or decides inside an adapter is coupled to details its caller should own. | {symbol} fails at least one dependency check named in this finding: a collaborator built in place, a concrete I/O type held outside an adapter, or a decision inside an adapter on a value that arrived from outside it. | Receive collaborators as parameters or fields that the composition root sets.; Depend on a small interface declared where it is used, listing only the methods called.; Keep an adapter to moving data: pass values into one query or call, map what comes back, and let the caller decide.; Compare the constructed, supplied and consumed origins in the evidence; origin lists overlap and are not a score. | Introducing a facade or moving code solely to hide a dependency.; Declaring an interface that mirrors every method of the concrete type. |
| feature-envy | Concentrated access to another value can indicate misplaced behavior. | {symbol} meets the configured foreign-access and ratio conditions; behavior may belong nearer a qualifying foreign value. Zero own accesses satisfies the ratio condition once the foreign minimum is met. | Review each qualifying foreign value and its contributing accesses.; Consider moving cohesive behavior toward the owner of that data. (only when a qualifying type is local); A qualifying value's type is declared in another package, so Go cannot take new methods on it. Consider a local type that wraps it and owns this behavior, or a value holding only the fields this code reads. (only when a qualifying type is foreign) | Renaming or aliasing a collaborator solely to split the access count. |
| data-clump | Repeated groups of named parameters or struct fields can indicate a missing shared concept. | The parameter or field multiset anchored at {symbol} recurs at the configured support and size; it may represent a missing domain object. | Inspect the participating signatures and struct types for a shared domain concept.; Introduce a parameter object only if the values belong together.; Every member of this clump has a primitive type. Consider a distinct named type for each kind of value, such as one ID type per identifier; the type checker would then see the clump and reject values passed in each other's place. (only when every member's type is primitive) | Bundling unrelated values solely to silence the repeated-parameter rule. |
| cosmetic-extraction | Single-use helper sequences can retain the original procedure's coupling while hiding its metrics. | {symbol} has helper clusters meeting the configured overlap conditions, and candidate expansion exceeds a configured metric limit; this may be cosmetic decomposition even if the helper names sound meaningful. | Review the qualifying helpers with their shared inputs and dependencies.; Establish cohesive boundaries with distinct ownership and collaboration. | Creating stepOne/stepTwo/stepThree helpers solely to satisfy metrics.; Treating a meaningful name as proof of a meaningful boundary.; Suppressing the case without documented justification. |

All cases retain the same template for their smell regardless of severity, suppression, or history; provisional review notes are separate.

#### Misfactorings

Avoid lines learned from pilots live in a separate library keyed by smell, not in the templates above. Each case's Avoid list is its template's Avoid cells followed by its rule's misfactorings, in this order. A rule has at most three misfactorings, and every entry cites at least one pilot case that showed the move; a test enforces both. Retire an entry when two consecutive pilots record no instance of its move. Seed entries cite placeholder ids (`audit-107-<smell>-<n>`) until the issue 107 audit's case ids are recorded.

| Smell | Avoid (appended after the template's Avoid cells) |
|---|---|
| duplicate-code | Telling the copies apart with boolean flags. |
| duplicate-code | Merging the copies into a helper that takes two parameters of the same type. |
| duplicate-code | Replacing per-type methods with reflection over struct tags, which turns a schema rename into a silent miss instead of a compile error. |
| prose-comment | Putting deleted reasoning back as a comment elsewhere. |
| high-cognitive-complexity | Turning a switch on a kind into several boolean traits. |
| excessive-dependencies | Moving construction into a helper the unit still calls. |

## Implementation constraints

Use the Go standard analysis/type ecosystem (`go/packages`, AST, and type information) for source analysis. Columbo may reuse mature libraries for pinned metric algorithms but MUST own its smell rules, case model, output, configuration, virtual-inlining logic, and fixtures.

v1 does not shell out to golangci-lint, Revive, or an LLM.

## Acceptance requirements

The repository MUST contain fixture-based tests for every observable rule above, plus deterministic logical-row and compact-summary goldens for every smell, suppressed cases, history warnings, and provisional review notes. Tests use an explicitly fixed Go toolchain and environment. The following named acceptance scenarios are mandatory; fixture implementation and private test organization are implementer choices.

| Fixture | Required result |
|---|---|
| literal-cluster-exclusion | Candidate calls inside literals never form clusters, including inside their child blocks; they still count for helper eligibility and enclosing ordinary/expanded metrics. |
| reachable-cluster-ownership | An ancestor without a lexical cluster reports a qualifying cluster in a reachable candidate helper when its own expansion exceeds a limit. Both ancestor and helper may report cases; forwarding uses the physical owner's P. |
| cluster-sql-order | Two qualifying clusters and several calls on one line preserve owner, membership, and lexical order through clusters and byte offsets; member clues map to their cluster. |
| expansion-copy-evidence | Separate copies with identical source ranges and declaration chains retain distinct expansion_sites, including a call inside a copied literal also processed as an original child expression. Contribution sums reconcile with expanded metrics. |
| complexity-receipts | Multiple visitor increments at one token with equal diagnostic nesting aggregate by sum; different copy paths/nesting remain separate. Token ranges and pinned diagnostic nesting are locked by goldens. |
| structural-signature-names | Function-type parameter/result names and unnamed-interface method parameter/result names do not change clump keys; method names, type identities, order and variadic distinctions remain significant. |
| named-interface-dependencies | Named interfaces, aliases resolving to them, and generic named-interface instances use type:; genuinely unnamed interfaces use interface:. |
| generic-helper-interface | Candidate-method exclusion uses its unique call-site receiver instantiation, with a matching and a nonmatching instantiation and a caller-type-parameter case; hypothetical instantiations do not disqualify it. |
| dependency-site-ranges | Foreign identifiers/selections, explicit type syntax, callee/results, arguments and nested expression operations use designated ranges; same-site identity roles deduplicate while distinct overlapping sites remain. |
| cgo-physical-source | Original cgo declarations are subjects with physical receipts; generated wrappers add no subjects/references/interfaces. Unavailable original-source/type correspondence exits 2 before stdout delivery. |
| generated-marker | The standard literal-period marker excludes a file; a backslash followed by another character does not satisfy the marker. Existing placement requirements still apply. |
| generated-exclusion | A selected production file excluded only by the marker emits exactly one `generated-exclusion` warning at the marker line naming the file and its function/method declaration count; a module without such a file emits none; a configured exclude matching the file suppresses the warning. Cases, case IDs, totals, and exit status are identical with and without the warning. |
| blank-function-identities | Multiple func _ declarations receive separate file-local _#N symbols and cases, participate in applicable signature/body rules, and cannot be candidates. |
| overlap-comparison-evidence | A passing mean with an individual overlap below its threshold reports null comparison fields on individual overlaps, configured >= on means, and the helper minimum on helper-count. |
| output-write-failure | A pre-publication fatal error preserves earlier snapshots and any existing destination and leaves stdout empty. An injected summary sink accepting a prefix then failing produces exit 2 and a stderr diagnostic even after successful publication; its partial stdout is permitted. |
| threshold-boundaries | Long Function, parameters, and complexity: at T no case, at T+1 case. Feature Envy, clump size/support and helper-count/overlaps: at their inclusive minima qualify, below any required minimum do not. Configure other metrics out of the way. |
| severity-and-exits | Each smell alone with fail exits 1; warn-only exits 0; off emits no case. Discovered FAIL plus a fatal error exits 2 with empty stdout. |
| config-merge | Partial severity/threshold overrides retain other defaults; exclude [] clears defaults; omitted exclude retains them; generated exclusion remains mandatory. |
| config-invalid | Duplicate/unknown/null fields, unsupported version, fractional counts, infinity/NaN, zero counts/ratio, helper minimum 1, invalid severity/glob/multidocument YAML all exit 2. Zero and one overlap values are valid. |
| module-and-tests | One-module production packages analyze; in-package and external `_test.go` files produce no findings or semantic evidence, and malformed tests or test-only imports do not affect analysis; multi-module/outside-module/no-module/unmatched patterns fail. |
| exclusions-and-errors | Excluded/generated declarations create no cases/clump occurrences/directive errors; their second helper call or function-value reference still disqualifies the helper. A type error in an excluded build-selected file exits 2. |
| callable-scope | No independent literal/interface/function-type cases; bodyless declarations participate only in signature rules; ordinary enclosing metrics retain literal contributions. |
| physical-lines | Empty body=0; func f(){ a(); b() }=1; comment/brace-only lines=0; multiline raw-string token includes every spanned line; multiline syntax counts only token-bearing non-brace/non-semicolon lines. |
| dependency-identities | pkg.Client contributes package:pkg plus type:pkg.Client; repeated references do not increase count; two instances of one interface share one dependency; aliases/pointers collapse to their named target, distinct named types remain distinct. |
| dependency-exemptions | Receiver type and every unexported same-package named type are excluded regardless of file span; a callee's body never contributes ordinary dependencies. |
| private-type-dispersion | Three production files produce no warning at the default threshold; the fourth does. The defining file counts, *_test.go files do not, cross-file direct field accesses are reported, and dispersion does not change function dependency sets. |
| feature-envy-values | Alias variables remain separate; reassignment preserves variable key; x.Child.Name attributes Child to x and Name to x.Child; call-rooted/index-rooted values do not qualify. |
| feature-envy-selectors | Method selector+invocation counts 1; promoted method counts 1; method expression counts 0; multiple qualifying foreign values produce one case with all receipts. |
| clump-normalization | Loose name and type must both match; orgID, orgId and org match each other but not orgID int, and avoid and uuid keep their names; context.Context, unnamed, and blank parameters do not contribute; aliases match; distinct named types differ; variadic T matches []T; generic parameters alpha-normalize. |
| clump-common-signatures | Three functions sharing (ctx, orgID, sectionID, studentIDs) and several taking ctx with differently named strings yield one case over the loose names org, section, and studentids, supported only by the three. |
| clump-struct-fields | Two structs holding (repo, catalog, now), where repo is a different interface in each, and a constructor taking the same three yield one case over catalog, now and repo interface, supported by all three; the struct anchor stores as a declaration. Embedded, blank and context.Context fields do not contribute. A repo interface in two occurrences and a concrete repo in a third do not match. |
| clump-closed-support | With support threshold 3, ABC in four signatures and ABCD in three yields one case over ABC supported by all four; ABCD and ABCE in three signatures each yield one case over ABC supported by all six; ABC and ABCD with identical support yields only ABCD. Repeated equal signatures at different declarations each contribute support. |
| helper-references | Direct functions/concrete methods/generic instances resolve; first-class/multiple references, excluded callers, or implemented known interface methods disqualify as specified. |
| helper-forwarding | With P={a,b}, helper(a,a) forwards {a}, overlap=0.5; helper(a,b) is 1; helper(a.Field,b) is 0.5; empty P is 0. Use immediate caller P at every level. |
| swappable-parameters | Public Analyze reports short and long same-type parameter groups with one stable LC-4 case, exact type identity, pair counts, configurable severity and justified suppression. Long-list threshold crossings do not duplicate LC-4. Real CLI snapshots prove a duplicate cure introduces a short helper warning, safe role types or a parameter object clear it, and PR feedback distinguishes introduced, unchanged and worsened pair counts. Populated schema 9 to 12 snapshots remain readable. |
| forwarding-function | Public Analyze reports unchanged calls, receiver and method-expression forwarding, generic and variadic forwarding, and declarations used as values. Adapters, extra work, entry points and recursion do not report. Severity, justified suppression, saved failure evidence, and populated schema-9/schema-10 snapshots remain supported. |
| cluster-boundaries | Opposite if branches, loop/surrounding statements, return/go/defer/literal sites never form one cluster; non-call assignments do not break a sequence; fmt.Errorf/log exceptions do not break it; custom logging calls do. |
| maximal-clusters | A maximal cluster failing mean overlap does not trigger because a smaller subsequence would pass; two passing clusters produce one parent case with both clusters. |
| expanded-lines | Standalone 3-line helper=3; assignment to that call=4; two standalone calls on one line with expanded lengths 2 and 3 total 5; nonexpanded surrounding tokens retain one original bucket. |
| expanded-complexity | Helper with one ordinary if called at caller nesting depth 2 contributes 3; helper return does not terminate traversal; expression calls, go/defer, literals, logical operators, and cycle cutoffs follow the interception model. |
| expansion-boundaries | Stop at noncandidates; expand all reachable candidates, not only qualifying cluster members; retain the first repeated call at a cycle cutoff. Virtual metrics alone never create Long Function/High Cognitive Complexity cases. |
| cosmetic-severity | Turning Long Function and High Cognitive Complexity off does not disable Cosmetic Extraction's threshold comparison. Setting Cosmetic Extraction off does. |
| cosmetic-arbitrary-extraction | stepOne/stepTwo/stepThree-style single-use extraction meeting all conditions remains FAIL; names never change results. |
| cosmetic-meaningful-but-strict | A plausibly meaningful payment/inventory decomposition meeting all conditions remains FAIL and includes CE-001. This fixture documents intentional noise rather than objective architectural invalidity. |
| cosmetic-distinct-boundaries | Distinct forwarding/dependency sets below a required overlap clear Cosmetic Extraction when all other configured smells clear. |
| suppression-validation | Attached single-smell justified directives apply; short/unknown/Data Clump/duplicate/misattached directives are fatal; unrelated comments in the doc group are allowed. |
| suppression-accounting | Suppressed FAIL stays in cases with original verdict, suppressed=true, review/evidence retained, contributes only suppressed count, and does not cause exit 1. Unused/off-smell directives warn. |
| identities-and-schema | IDs survive line shifts of a normal named declaration, severity/history/review/suppression changes; Data Clump anchor/key and init numbering follow the contract; ordered child rows, schema, nulls, and empty-list distinction match goldens. |
| history-provenance | Commits tie-break by hash; first-parent changed files match receipts; renames are not followed; history availability and max-commits never alter cases' identity/verdict or exit code. Disabled history performs no Git access. |
| history-failure | Discard partial receipts and emit one generic warning in SQLite, compact summary, and stderr; preserve static-analysis verdicts. |
| dogfooding-release | Provisional entries render only on applicable emitted cases, including suppressed/WARN; no metric/ID/verdict changes; public release rejects provisional entries and resolved entries generate no notes. |

SQLite acceptance also covers empty snapshots, successive fresh default filenames with the prescribed token shape, preservation of earlier snapshots, refusal of every existing explicit destination, competing creation immediately before publication, interrupted/disk writes, SQL-only readers of saved databases, logical determinism, self-contained delivery, foreign-key and cross-case rejection, scored/inventory separation, numeric/list/null preservation, source/expansion fidelity, exact case-history file subsets, discovery and all documented queries. Use Go 1.25.1, Linux/amd64, `CGO_ENABLED=0`, and a pinned compatible embedded SQLite driver. Preserve the strict default-policy `./...` self-check, and retain the self-check SQLite snapshot and publication metadata even when findings fail the job; keep the query fixture's explicit fresh runner-temp path. A bounded fresh-agent comparison against the development-only previous JSON-plus-jq baseline records correctness/fidelity, query failures/retries, tool calls, and context volume; efficiency is informational. Ship no legacy reporting architecture.

All seven default FAIL smells must be individually demonstrated. Fixtures must also pin gocognit v1.2.0 values for its supported constructs, including direct recursion and nested literals; README prose about broader recursion does not supersede the pinned visitor. Public-release validation is a checked-in validation command or test selected by the release workflow; ordinary test runs support provisional policies during dogfooding.

## Non-goals for v1

Columbo does not replace the compiler, gofmt, go vet, Staticcheck, security scanners, or correctness linters. It does not automatically rewrite code. It does not use an LLM for enforcement. It does not automatically merge multiple smells into architectural cases. Git-history evidence does not affect verdicts.

## Definition of done

v1 is done when the CLI, configuration, seven smell rules, virtual inlining, suppressions, SQLite snapshots and SQL-backed compact summaries, stable case identity, optional history evidence, exit semantics, and acceptance fixtures above are implemented and all tests pass.

Dogfooding status defers policy evaluation, not implementation behavior. Public v1 additionally requires the Dogfooding policies release gate to pass. There are no implementation questions intentionally deferred by this specification. If an implementation detail is not externally observable and does not alter these requirements, the implementer may choose it.

## Duplicate-code findings (dupl integration)

This additive rule extends the original seven-rule baseline. Use `github.com/mibk/dupl v1.1.0` as an embedded dependency, with its Go parser, serialized syntax tree, suffix-tree matching and complete-syntax-unit filtering. Columbo supplies its already-selected included physical source files; do not crawl additional packages, excluded/generated files, dependency modules, inactive build-tag files, or tests outside the existing production-only universe. Detector parse failures are analysis failures (exit 2), never silently skipped files.

Register `duplicate-code` severity (default `warn`, accepting `fail`, `warn`, `off`) and the positive integer threshold `duplicate-tokens` (default 50). The minimum is inclusive and counts serialized AST nodes, not Go lexer tokens or lines. Identifier/literal values are ignored. Matches establish structural resemblance, not semantic equivalence, duplicated intent, or a mandatory extraction. `off` skips detector work. The warning default reflects the calibration's mixture of shared policy and harmless syntax; existing seven severities remain default FAIL.

Emit one case per structural clone group with at least two distinct function-anchored fragments. Coalesce the detector's repeated group emissions, deduplicate fragments by file/start offset, and sort physical ranges before choosing the primary anchor. Sort group hashes and existing report collections deterministically. Use the dupl structural hash as the case identity discriminator; absolute workspace paths never enter case identity or persisted evidence. Each fragment is anchored to its first overlapping physical function declaration; preserve the complete matched range even when it spans functions. Matches entirely outside function declarations are outside this initial report contract. A documented function suppression on the canonical primary anchor follows the existing suppression contract; a directive on a supporting copy does not suppress the group.

Store `duplicate-tokens` (inclusive configured minimum) and `duplicate-fragments` (no threshold) clues, both explicitly linked to all `duplicate-fragment` source receipts. Each receipt includes module-relative file, start/end lines, exclusive byte offsets, the anchor's typed declaration, and AST token count. Keep all copies, including groups larger than two, without manufacturing pairwise findings. Summary WARN/FAIL counts count groups. Normal history, severity, suppression, source evidence, and identity handling apply.

Each fragment of the group is also one failure on check `EC-2`, asked as "Is the code free of repetition?", in receipt order. Its source is the fragment clipped to its anchor declaration, so a match that begins at the package clause starts at the function, and its quote is the first non-blank physical line from the line where that range starts, trimmed. The cure is "Parameterize Function." when every copy has the same Go lexer tokens as the primary fragment apart from basic literal values (declaration names are skipped) and at least one literal differs; otherwise it is "Extract Function." A group of three or more fragments drops the Avoid line about extracting ordinary Go boilerplate, because three copies are past the point where a shared operation is speculative.

Long Function, High Cognitive Complexity and Feature Envy cases cross-reference the same groups, which are found before any declaration rule runs. For each fragment overlapping the case's declaration, clipped to that declaration, the case gains one `EC-2` failure per other copy in the group, with `Repeats` set to that copy clipped to its own anchor. The cure follows the same literal-only rule, applied to the pair. With `duplicate-code` off no groups are found and no cross-reference is made.

Twin literals are a second source of duplicate-code cases, for the shape a 50-node token match misses: two parameter structs filled the same way for an insert and an update. Within one package, two or more keyed composite literals of the same named struct type inside included function declarations, with identical key sets of at least `twinLiteralMinKeys` (4, a first guess to calibrate) keys, form a group. A group whose every literal lies inside the fragments of one dupl group is already shown by that case and adds nothing. Otherwise it becomes a duplicate-code case with the same identity rule, where the discriminator is `twin-literal:<package>:<type>:<sorted keys>`, `duplicate-fragment` receipts on each literal, a `twin-literal-keys` clue (inclusive minimum) and a `duplicate-fragments` clue, and one `EC-2` failure per literal with cure "Extract Function that builds the value once."

Method families are a third source, for per-type methods that compare or copy different fields through the same helpers, which token matching sees two at a time at most. Within one package, `methodFamilyMinMembers` (3) or more methods with the same name, on distinct receiver types, with the same parameter and result types once the receiver's own named type is read as one placeholder, whose bodies call the same non-empty set of package-level functions declared in that package, form a family. The same dupl-coverage skip applies. The case uses discriminator `method-family:<package>:<name>:<shape>:<helpers>`, a `duplicate-fragment` receipt per method, a `method-family-members` clue (inclusive minimum), and one `EC-2` failure per method with cure "One function walking a per-type list of field pairs."

Extend the SQLite case smell constraint to accept `duplicate-code`; the relational layout and application/schema identity remain unchanged. Add a typed query for ordered duplicate source ranges and project them into the compact summary and the existing Checks API finding message, rather than introducing another artifact format. The annotation stays on the primary fragment and names every supporting range.

Acceptance covers exact and renamed/literal-changed copies, groups of three, same-file copies, excluded/generated/unselected/test sources, inclusive threshold and severity, repeated analysis identity/evidence, source offsets and typed relationships, anchor suppression, SQLite clue-to-receipt links, summaries, and GitHub annotation messages. Approximate clones with edits may evade dupl and zero findings do not prove absence of duplication.

## Repeated Variant Decision amendment

The repeated-variant decision rule adds `repeated-variant-decision` at default FAIL with two inclusive structural minima. Its domain-only case identity overrides the ordinary primary-declaration identity rule. RVD-001 is provisional and applies to every emitted case. Source receipt spelling is stored explicitly. This amendment adds an eighth default FAIL smell; duplicate-code remains independent and defaults to WARN.

A domain has one of three kinds: a named integer or string type compared with its constants, a named interface switched on by type, or a **kind flag**. A kind flag domain is a struct type declared in the module, as read by one package: its bool fields, and its plain `string` fields compared with constants. A bool field test decides both of its values. A string field site needs two or more constants, as a typed value site does. A flag site is an if chain or a switch whose every condition reads fields of that one type, alone, negated or joined with `&&` and `||`. An if without an else that is a loop body's only statement, or whose body is a bare `continue`, filters a collection and is not a flag site. Every flag case carries one failure, check `HC-4`, ask "Is a kind modeled as a type rather than a flag?", quoting the first site's header (the `if` or `switch` line, or the first `case` of a tagless switch), cure "Replace Conditional with Polymorphism." `TestKindFlagAcceptance` pins a string kind switch and the same kind rewritten as boolean traits; `TestKindFlagPasses` pins one site, a lone comparison per site, parameters, mixed conditions and loop filters.

## Selection + Use Coupling (SUC-001)

The [Selection + Use Coupling specification](docs/selection-use-coupling.md)
extends this specification with `selection-use-coupling` (default FAIL), the
`selection-use-implementations` threshold (default 2, minimum 2), local reaching
origins, construction/runtime exemptions, stable declaration-plus-role identity,
and the selected-role/implementation/message evidence contract. It is independent
of Repeated Variant Decision, Duplicate Code, and Excessive Dependencies.

## Common-role inference

[Common-role inference](docs/common-role-inference.md) supplies deterministic, minimal observed-role evidence in selection/use and repeated-variant contexts. It is not a smell and cannot independently change verdicts. Schema version 2 persists role candidates, players, messages, interface matches, source receipts and links to existing cases.

## Cross-case correlation: missing polymorphic role

The non-enforcing correlation contract is specified in
[docs/missing-polymorphic-role.md](docs/missing-polymorphic-role.md).
Correlations join independently justified cases and common-role evidence. They
never create an additional verdict, change a member case ID or suppression, or
publish an additional GitHub error annotation. MPR-001 is provisional.
