"""Pull request feedback against real snapshots and an in-memory pull request."""

import contextlib
import importlib.util
import io
import inspect
import json
import os
from pathlib import Path
import re
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
from urllib.error import HTTPError
from urllib.parse import urlsplit

spec = importlib.util.spec_from_file_location("github_feedback", Path(__file__).with_name("github-feedback.py"))
feedback = importlib.util.module_from_spec(spec)
sys.modules[spec.name] = feedback
spec.loader.exec_module(feedback)
columbo_snapshot = sys.modules["columbo_snapshot"]

HEAD_SHA = "c" * 40
PARAMETERS = "C-ad03ea5957"
LONG_FUNCTION = "C-b10bccb46b"
FEATURE_ENVY = "C-4063b2b57c"
DEPENDENCIES = "C-4fb5041cb7"
COLLABORATOR_ASK = "Is the collaborator received rather than built?"
REPETITION_ASK = "Is the code free of repetition?"
PROSE_COMMENT = "C-bd6e66f9ad"
NARRATION_ASK = "Does this comment say something the code cannot?"
CONSTRAINT_ASK = "Is this rule enforced by the code rather than stated beside it?"


def rename_case(path, old, new):
    with contextlib.closing(sqlite3.connect(path)) as db, db:
        tables = [row[0] for row in db.execute(
            "SELECT m.name FROM sqlite_master m, pragma_table_info(m.name) p WHERE m.type='table' AND p.name='case_id'")]
        for table in tables:
            db.execute(f"UPDATE {table} SET case_id=? WHERE case_id=?", (new, old))
        db.execute("UPDATE cases SET id=? WHERE id=?", (new, old))


def edit(path, *statements):
    with contextlib.closing(sqlite3.connect(path)) as db, db:
        for statement in statements:
            db.execute(*statement) if isinstance(statement, tuple) else db.execute(statement)


def add_failure(path, case_id, ordinal, line, quote, check="LC-1", ask=COLLABORATOR_ASK, cure="Inject Dependency.",
                end_line=None):
    edit(path, ("""
        INSERT INTO case_failures(case_id,ordinal,check_id,ask,source_kind,file_id,start_line,end_line,
                                  start_offset,end_offset,quote,cure)
        SELECT c.id,?,?,?,'construction',d.file_id,?,?,0,0,?,? FROM cases c
        JOIN declarations d ON d.id=c.primary_declaration_id WHERE c.id=?
    """, (ordinal, check, ask, line, end_line or line, quote, cure, case_id)))


def downgrade_to_version_9(path):
    edit(path, "DROP TABLE case_failures", "PRAGMA ignore_check_constraints=ON",
         "UPDATE report SET schema_version=9", "PRAGMA user_version=9")


class FakePullRequest:
    """Stores comments and threads the way GitHub reports them back."""

    def __init__(self, files, forbid_writes=False, reject_lines=False, forbid_resolve=False):
        self.changed_files = files
        self.forbid_resolve = forbid_resolve
        self.forbid_writes, self.reject_lines = forbid_writes, reject_lines
        self.review, self.issue, self.threads = {}, {}, {}
        self.writes = []
        self.next_id = 1000

    def write(self, *record):
        if self.forbid_writes:
            raise feedback.PermissionDenied("HTTP 403")
        self.writes.append(record)
        self.next_id += 1
        return self.next_id

    def files(self):
        return self.changed_files

    def review_comments(self):
        return [dict(id=key, body=value["body"]) for key, value in self.review.items()]

    def issue_comments(self):
        return [dict(id=key, body=value["body"]) for key, value in self.issue.items()]

    def review_threads(self):
        return [dict(id=key, isResolved=value["resolved"], comments=dict(nodes=[dict(databaseId=value["comments"][0])]))
                for key, value in self.threads.items()]

    def create_review_comment(self, body, path, line=None):
        if line and self.reject_lines:
            raise feedback.Unprocessable("HTTP 422")
        comment = self.write("create-review", path, line)
        self.review[comment] = dict(body=body, path=path, line=line)
        self.threads[f"T{comment}"] = dict(resolved=False, comments=[comment])
        return dict(id=comment)

    def create_issue_comment(self, body):
        comment = self.write("create-issue")
        self.issue[comment] = dict(body=body)
        return dict(id=comment)

    def edit_comment(self, kind, comment_id, body):
        self.write("edit", kind.value, comment_id)
        (self.review if kind is feedback.Kind.REVIEW else self.issue)[comment_id]["body"] = body

    def reply(self, comment_id, body):
        reply = self.write("reply", comment_id, body)
        self.review[reply] = dict(body=body, in_reply_to=comment_id)
        next(thread for thread in self.threads.values() if comment_id in thread["comments"])["comments"].append(reply)

    def set_thread_resolved(self, thread_id, resolved):
        if self.forbid_resolve:
            raise feedback.PermissionDenied("GraphQL request was forbidden")
        self.write("resolve" if resolved else "unresolve", thread_id)
        self.threads[thread_id]["resolved"] = resolved

    def finding(self, case_id):
        for kind, store in ((feedback.Kind.REVIEW, self.review), (feedback.Kind.ISSUE, self.issue)):
            for key, value in store.items():
                parsed = feedback.parse_marker(value["body"])
                if parsed and parsed[0] == case_id:
                    return kind, key, value, parsed[1]
        return None

    def thread_of(self, comment_id):
        return next(thread for thread in self.threads.values() if comment_id in thread["comments"])

    def replies_to(self, comment_id):
        return [value["body"] for value in self.review.values() if value.get("in_reply_to") == comment_id]


def patch_adding(*lines):
    return "\n".join(f"@@ -{line},0 +{line} @@\n+added" for line in lines)


class PullRequestHTTPFixture:
    """A small GitHub HTTP fixture for the comment operations used by feedback."""

    def __init__(self, files, forbid_writes=False, reject_lines=False, forbid_resolve=False, review_targets=None):
        self.files = files
        self.review_targets = {"source.go": {7}} if review_targets is None else review_targets
        self.forbid_writes = forbid_writes
        self.reject_lines = reject_lines
        self.forbid_resolve = forbid_resolve
        self.comments = {"pulls": {}, "issues": {}}
        self.threads = {}
        self.next_id = 1

    def response(self, request, timeout):
        path = urlsplit(request.full_url).path
        method = request.get_method()
        body = json.loads(request.data) if request.data else {}
        if path == "/graphql":
            result = self.graphql(request, body)
        else:
            result = self.rest(request, method, path, body)
        response = io.BytesIO(json.dumps(result).encode())
        response.headers = {}
        return response

    def rest(self, request, method, path, body):
        parts = path.split("/")
        area = parts[4]
        if method == "GET":
            return self.files if parts[-1] == "files" else list(self.comments[area].values())
        if self.forbid_writes:
            raise HTTPError(request.full_url, 403, "forbidden", {}, None)
        if method == "PATCH":
            comment = self.comments[area][int(parts[-1])]
            comment["body"] = body["body"]
            return comment
        if "line" in body and self.reject_lines:
            raise HTTPError(request.full_url, 422, "invalid line", {}, None)
        comment = {"id": self.next_id, "body": body["body"]}
        self.next_id += 1
        if parts[-1] == "replies":
            comment["in_reply_to_id"] = int(parts[-2])
        elif area == "pulls":
            if body["commit_id"] != HEAD_SHA or body["path"] not in self.review_targets:
                raise AssertionError("unexpected review target")
            if "line" in body:
                if body["line"] not in self.review_targets[body["path"]] or body["side"] != "RIGHT":
                    raise AssertionError("unexpected line target")
            elif body["subject_type"] != "file":
                raise AssertionError("missing file target")
            self.threads[f"thread-{comment['id']}"] = {
                "id": f"thread-{comment['id']}", "isResolved": False,
                "comments": {"nodes": [{"databaseId": comment["id"]}]}}
        self.comments[area][comment["id"]] = comment
        return comment

    def graphql(self, request, body):
        query, variables = body["query"], body["variables"]
        if query.startswith("mutation"):
            if self.forbid_resolve:
                return {"errors": [{"type": "FORBIDDEN", "message": "forbidden"}]}
            self.threads[variables["id"]]["isResolved"] = "unresolveReviewThread" not in query
            return {"data": {}}
        if (variables["owner"], variables["name"], variables["number"]) != ("example", "repo", 7):
            raise AssertionError("unexpected pull request")
        return {"data": {"repository": {"pullRequest": {"reviewThreads": {
            "nodes": list(self.threads.values()),
            "pageInfo": {"hasNextPage": False, "endCursor": None}}}}}}


class PullRequestContractTests(unittest.TestCase):
    operations = ("files", "review_comments", "issue_comments", "review_threads", "create_review_comment",
                  "create_issue_comment", "edit_comment", "reply", "set_thread_resolved")

    def test_fake_signatures_match_the_production_role(self):
        for name in self.operations:
            with self.subTest(operation=name):
                self.assertEqual(inspect.signature(getattr(feedback.PullRequest, name)),
                                 inspect.signature(getattr(FakePullRequest, name)))

    @contextlib.contextmanager
    def pull_request(self, implementation, **options):
        files = [{"filename": "source.go", "patch": patch_adding(7)}]
        if implementation == "fake":
            yield FakePullRequest(files, **options)
            return
        fixture = PullRequestHTTPFixture(files, **options)
        client = feedback.GitHubClient("test-token")
        client.last_write = None
        with patch.object(feedback, "urlopen", autospec=True, side_effect=fixture.response), \
                patch.object(client, "sleep", autospec=True):
            yield feedback.PullRequest(client, "example/repo", 7, HEAD_SHA)

    def test_comment_lifecycle_has_the_same_public_behavior(self):
        for implementation in ("fake", "production"):
            with self.subTest(implementation=implementation), self.pull_request(implementation) as pr:
                self.assertEqual([{"filename": "source.go", "patch": patch_adding(7)}], pr.files())
                self.assertEqual([], pr.review_comments())
                self.assertEqual([], pr.issue_comments())
                self.assertEqual([], pr.review_threads())
                line = pr.create_review_comment("line finding", "source.go", line=7)["id"]
                file = pr.create_review_comment("file finding", "source.go")["id"]
                issue = pr.create_issue_comment("fallback finding")["id"]
                self.assertEqual({line: "line finding", file: "file finding"},
                                 {item["id"]: item["body"] for item in pr.review_comments()})
                self.assertEqual({issue: "fallback finding"},
                                 {item["id"]: item["body"] for item in pr.issue_comments()})
                pr.edit_comment(feedback.Kind.REVIEW, line, "updated line")
                pr.edit_comment(feedback.Kind.ISSUE, issue, "updated fallback")
                pr.reply(line, "cleared")
                self.assertEqual(["cleared", "file finding", "updated line"],
                                 sorted(item["body"] for item in pr.review_comments()))
                self.assertEqual(["updated fallback"], [item["body"] for item in pr.issue_comments()])
                threads = pr.review_threads()
                self.assertEqual({line, file}, {thread["comments"]["nodes"][0]["databaseId"] for thread in threads})
                thread = next(thread for thread in threads if thread["comments"]["nodes"][0]["databaseId"] == line)
                self.assertFalse(thread["isResolved"])
                pr.set_thread_resolved(thread["id"], True)
                self.assertTrue(next(item for item in pr.review_threads() if item["id"] == thread["id"])["isResolved"])
                pr.set_thread_resolved(thread["id"], False)
                self.assertFalse(next(item for item in pr.review_threads() if item["id"] == thread["id"])["isResolved"])

    def test_permission_and_line_errors_have_the_same_public_behavior(self):
        for implementation in ("fake", "production"):
            with self.subTest(implementation=implementation):
                with self.pull_request(implementation, forbid_writes=True) as pr:
                    with self.assertRaises(feedback.PermissionDenied):
                        pr.create_issue_comment("finding")
                with self.pull_request(implementation, reject_lines=True) as pr:
                    with self.assertRaises(feedback.Unprocessable):
                        pr.create_review_comment("finding", "source.go", line=7)
                    self.assertIn("id", pr.create_review_comment("fallback", "source.go"))
                with self.pull_request(implementation, forbid_resolve=True) as pr:
                    pr.create_review_comment("finding", "source.go", line=7)
                    with self.assertRaises(feedback.PermissionDenied):
                        pr.set_thread_resolved(pr.review_threads()[0]["id"], True)


class FeedbackTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.root = Path(self.directory.name)
        fixture = Path(os.environ["COLUMBO_TEST_SNAPSHOT"])
        self.head = self.root / "head.sqlite"
        self.base = self.root / "base.sqlite"
        shutil.copyfile(fixture, self.head)
        shutil.copyfile(fixture, self.base)
        rename_case(self.base, PARAMETERS, "C-0000000001")
        edit(self.base, f"UPDATE clues SET numeric_value=10 WHERE case_id='{LONG_FUNCTION}' AND ordinal=0")
        event = self.root / "event.json"
        event.write_text(json.dumps(dict(pull_request=dict(
            number=7, head=dict(sha=HEAD_SHA, repo=dict(full_name="example/repo"))))))
        self.environment = dict(GITHUB_EVENT_PATH=str(event), GITHUB_REPOSITORY="example/repo",
                                GITHUB_STEP_SUMMARY=str(self.root / "summary.md"))

    def tearDown(self):
        self.directory.cleanup()

    def run_feedback(self, pull_request, head=None, sha=HEAD_SHA, extra=(), working_directory="."):
        if sha != HEAD_SHA:
            event = json.loads(Path(self.environment["GITHUB_EVENT_PATH"]).read_text())
            event["pull_request"]["head"]["sha"] = sha
            Path(self.environment["GITHUB_EVENT_PATH"]).write_text(json.dumps(event))
        argv = ["--head-snapshot", str(head or self.head), "--head-exit-code", "1",
                "--base-snapshot", str(self.base), "--working-directory", working_directory,
                "--evidence", str(self.root / "feedback.json"), *extra]
        opened = []

        def open_pull_request(repository, event):
            opened.append((repository, event.number))
            return pull_request
        output = io.StringIO()
        with contextlib.redirect_stdout(output):
            self.assertEqual(0, feedback.main(argv, self.environment, open_pull_request))
        self.opened = opened
        self.evidence = json.loads((self.root / "feedback.json").read_text())
        return output.getvalue()

    def cases(self, path=None):
        return feedback.read_cases(path or self.head, ".")

    def test_default_factory_publishes_with_the_real_github_adapter(self):
        fixture = PullRequestHTTPFixture(
            [{"filename": "all.go", "patch": patch_adding(14, 27)}],
            review_targets={"all.go": {14, 27}})
        evidence_path = self.root / "default-factory.json"
        argv = ["--head-snapshot", str(self.head), "--head-exit-code", "1",
                "--base-snapshot", str(self.base), "--evidence", str(evidence_path)]
        environment = dict(self.environment, GH_TOKEN="test-token")
        with patch.object(feedback, "urlopen", autospec=True, side_effect=fixture.response), \
                patch.object(feedback, "WRITE_SPACING_SECONDS", 0), contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(0, feedback.main(argv, environment))
        evidence = json.loads(evidence_path.read_text())
        self.assertEqual({"head_sha": HEAD_SHA, "skipped": None, "findings": 2,
                          "outcomes": {"created": 2, "updated": 0, "reopened": 0, "cleared": 0}}, evidence)
        self.assertEqual({PARAMETERS, LONG_FUNCTION},
                         {feedback.parse_marker(comment["body"])[0] for comment in fixture.comments["pulls"].values()})
        self.assertEqual({}, fixture.comments["issues"])

    # Reading the snapshot

    def test_failures_load_in_order_with_their_check(self):
        add_failure(self.head, LONG_FUNCTION, 1, 20, "second := build()", check="EC-2")
        add_failure(self.head, LONG_FUNCTION, 0, 14, "client := store.NewClient(cfg)")
        with columbo_snapshot.open_snapshot(self.head) as snapshot:
            failures = snapshot.failures(LONG_FUNCTION)
            self.assertEqual([], snapshot.failures(PARAMETERS))
            pair_case = next(case for case in self.cases().values() if case.smell == "swappable-parameters" and case.symbol == "fixture.Parameters")
            self.assertEqual(["LC-4"], [failure.check for failure in snapshot.failures(pair_case.id)])
        self.assertEqual([("LC-1", 14, "client := store.NewClient(cfg)"), ("EC-2", 20, "second := build()")],
                         [(failure.check, failure.line, failure.quote) for failure in failures])
        self.assertEqual(("all.go", COLLABORATOR_ASK, "Inject Dependency."), (failures[0].path, failures[0].ask, failures[0].cure))

    def test_a_snapshot_written_before_failures_still_reads(self):
        downgrade_to_version_9(self.head)
        with columbo_snapshot.open_snapshot(self.head) as snapshot:
            self.assertEqual([], snapshot.failures(LONG_FUNCTION))
        self.assertIn(LONG_FUNCTION, self.cases())

    # What gets reported

    def test_only_introduced_and_worsened_cases_are_reported(self):
        findings = feedback.compare(self.cases(self.base), self.cases())
        self.assertEqual({PARAMETERS: feedback.Change.INTRODUCED, LONG_FUNCTION: feedback.Change.WORSENED},
                         {finding.case.id: finding.change for finding in findings})

    def test_suppressed_head_cases_are_never_reported(self):
        edit(self.head, f"UPDATE cases SET suppressed=1 WHERE id='{PARAMETERS}'")
        findings = feedback.compare(self.cases(self.base), self.cases())
        self.assertEqual([LONG_FUNCTION], [finding.case.id for finding in findings])

    def test_a_case_is_worse_only_when_its_first_limit_moves_further_past(self):
        def case(limit):
            return feedback.Case("C-1", "long-function", "FAIL", "f", False, feedback.Span("a.go", 1, 2),
                                 "why", "diagnosis", first_limit=limit)

        def worse(before, after):
            return bool(feedback.compare({"C-1": case(before)}, {"C-1": case(after)}))
        Limit = feedback.Limit
        self.assertTrue(worse(Limit("lines", "f", 11, 10, ">"), Limit("lines", "f", 12, 10, ">")))
        self.assertFalse(worse(Limit("lines", "f", 12, 10, ">"), Limit("lines", "f", 12, 10, ">")))
        self.assertFalse(worse(Limit("lines", "f", 12, 10, ">"), Limit("lines", "f", 11, 10, ">")))
        self.assertTrue(worse(Limit("lines", "f", 12, 10, ">"), Limit("lines", "f", 12, 9, ">")))
        self.assertTrue(worse(Limit("ratio", "f", 0.5, 0.7, "<="), Limit("ratio", "f", 0.4, 0.7, "<=")))
        self.assertFalse(worse(Limit("lines", "f", 1, 10, ">"), Limit("other", "f", 50, 10, ">")))
        self.assertFalse(worse(Limit("count", "f", 1, 2, "!="), Limit("count", "f", 5, 2, "!=")))
        self.assertFalse(worse(None, Limit("lines", "f", 50, 10, ">")))

    def test_worsened_comment_names_the_moved_limit(self):
        pull_request = FakePullRequest([])
        self.run_feedback(pull_request)
        _, _, comment, _ = pull_request.finding(LONG_FUNCTION)
        self.assertIn("**Columbo: long-function** in `fixture.LongFunction` (made worse: function-lines fixture.LongFunction 10 → 11, limit > 10)",
                      comment["body"])

    # Reading the diff

    def test_added_lines_follow_the_right_side_of_each_hunk(self):
        patch_text = ("@@ -1,3 +1,4 @@\n context\n-removed\n+first\n+second\n context\n"
                      "@@ -40 +41,2 @@\n+third\n context\n\\ No newline at end of file")
        self.assertEqual({2, 3, 41}, feedback.added_lines(patch_text))
        self.assertEqual(set(), feedback.added_lines(None))
        diff = feedback.pull_request_diff([dict(filename="binary.png"), dict(filename="a.go", patch="@@ -0,0 +1 @@\n+x")])
        self.assertEqual({"binary.png": frozenset(), "a.go": frozenset({1})}, diff)

    # Where comments land

    def test_comment_lands_on_the_first_added_line_inside_a_receipt(self):
        case = self.cases()[LONG_FUNCTION]
        self.assertEqual(feedback.LineAnchor("all.go", 18), feedback.anchor(case, {"all.go": frozenset({5, 18, 20})}))

    def test_comment_falls_back_to_the_file_when_no_receipt_line_changed(self):
        case = self.cases()[LONG_FUNCTION]
        self.assertEqual(feedback.FileAnchor("all.go"), feedback.anchor(case, {"all.go": frozenset({200}), "other.go": frozenset({1})}))

    def test_comment_falls_back_to_a_receipt_file_in_the_diff(self):
        case = feedback.Case("C-1", "duplicate-code", "WARN", "f", False, feedback.Span("a.go", 1, 5), "why", "diagnosis",
                             receipts=(feedback.Span("a.go", 1, 5), feedback.Span("b.go", 10, 12)))
        self.assertEqual(feedback.LineAnchor("b.go", 11), feedback.anchor(case, {"b.go": frozenset({11})}))
        self.assertEqual(feedback.FileAnchor("b.go"), feedback.anchor(case, {"b.go": frozenset()}))

    def test_comment_falls_back_to_the_conversation_when_no_file_is_in_the_diff(self):
        pull_request = FakePullRequest([dict(filename="README.md", patch=patch_adding(1))])
        self.run_feedback(pull_request)
        self.assertEqual([("create-issue",), ("create-issue",)], pull_request.writes)

    def test_working_directory_prefixes_snapshot_paths(self):
        cases = feedback.read_cases(self.head, "./services/api/")
        self.assertEqual(feedback.Span("services/api/all.go", 14, 26), cases[LONG_FUNCTION].primary)
        pull_request = FakePullRequest([dict(filename="services/api/all.go", patch=patch_adding(15, 27))])
        self.run_feedback(pull_request, working_directory="services/api")
        self.assertEqual({("create-review", "services/api/all.go", 27), ("create-review", "services/api/all.go", 15)},
                         set(pull_request.writes))

    def prose_comment_case(self):
        add_failure(self.head, PROSE_COMMENT, 1, 7, "// Retries only once.", check="PC-2", ask=CONSTRAINT_ASK,
                    cure="Carry it in a type, name or guard, with a test.")
        return self.cases()[PROSE_COMMENT]

    def test_a_prose_comment_finding_lands_on_the_first_comment_the_pull_request_added(self):
        case = self.prose_comment_case()
        self.assertEqual(feedback.LineAnchor("comments.go", 7),
                         feedback.anchor(case, {"comments.go": frozenset({7, 9})}))
        body = feedback.render(feedback.Finding(case, feedback.Change.INTRODUCED))
        self.require_order(body, "**Columbo: prose-comment**",
                           f"- {NARRATION_ASK} Line 3: `// This intentional omission needs an executable regression test.`. Cure: Delete it.",
                           f"- {CONSTRAINT_ASK} Line 7: `// Retries only once.`. Cure: Carry it in a type, name or guard, with a test.",
                           f"**{feedback.LEADS_TITLE}**")
        self.assertNotIn("PC-", body)

    def test_a_prose_comment_finding_falls_back_to_the_package_clause_when_no_comment_was_added(self):
        case = self.prose_comment_case()
        self.assertEqual(feedback.LineAnchor("comments.go", 1),
                         feedback.anchor(case, {"comments.go": frozenset({5})}))

    def test_a_line_github_refuses_falls_back_to_a_file_comment(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))], reject_lines=True)
        self.run_feedback(pull_request)
        self.assertIn(("create-review", "all.go", None), pull_request.writes)

    # The comment

    def rendered(self, case_id):
        return feedback.render(feedback.Finding(self.cases()[case_id], feedback.Change.INTRODUCED))

    def require_order(self, body, *markers):
        positions = [body.index(marker) for marker in markers]
        self.assertEqual(sorted(positions), positions, markers)

    def test_a_finding_leads_with_its_failures_and_counts_last(self):
        add_failure(self.head, LONG_FUNCTION, 0, 14, "client := store.NewClient(cfg)")
        body = self.rendered(LONG_FUNCTION)
        case = self.cases()[LONG_FUNCTION]
        bullet = f"- {COLLABORATOR_ASK} Line 14: `client := store.NewClient(cfg)`. Cure: Inject Dependency."
        self.require_order(body, f"**Columbo: long-function** in `{case.symbol}` (introduced)",
                           f"FAIL, case `{LONG_FUNCTION}`.", bullet, f"**{feedback.LEADS_TITLE}**", "**Avoid**",
                           case.why, case.diagnosis, case.metrics[0], feedback.READING_NOTE, feedback.REACTION_PROMPT)
        self.assertNotIn("LC-1", body)

    def test_a_dependency_finding_names_its_failing_check_without_a_count(self):
        body = self.rendered(DEPENDENCIES)
        bullet = f'- {COLLABORATOR_ASK} Line 40: `sql.Open("driver", "dsn")`. Cure: Inject Dependency.'
        self.require_order(body, f"FAIL, case `{DEPENDENCIES}`.", bullet, f"**{feedback.LEADS_TITLE}**", "**Avoid**",
                           "<details><summary>Evidence</summary>")
        self.assertEqual((), self.cases()[DEPENDENCIES].metrics)
        self.assertNotIn("limit", body)

    def test_a_finding_with_no_failures_keeps_every_section_in_the_new_order(self):
        body = self.rendered(LONG_FUNCTION)
        case = self.cases()[LONG_FUNCTION]
        self.require_order(body, f"FAIL, case `{LONG_FUNCTION}`.", f"**{feedback.LEADS_TITLE}**", "**Avoid**",
                           case.why, case.diagnosis, case.metrics[0])
        self.assertIn(f"FAIL, case `{LONG_FUNCTION}`.\n\n**{feedback.LEADS_TITLE}**", body)

    def test_avoid_lists_catalog_lines_then_misfactorings(self):
        body = self.rendered(DEPENDENCIES)
        self.require_order(body, "- Declaring an interface that mirrors every method of the concrete type.",
                           "- Moving construction into a helper the unit still calls.")

    def test_a_failure_elsewhere_names_its_file_and_quotes_backticks_safely(self):
        edit(self.head, "INSERT INTO files(path) VALUES ('store/client.go')")
        add_failure(self.head, LONG_FUNCTION, 0, 7, "x := `raw`", cure="Inject Dependency")
        edit(self.head, ("UPDATE case_failures SET file_id=(SELECT id FROM files WHERE path='store/client.go') WHERE case_id=?",
                         (LONG_FUNCTION,)))
        body = self.rendered(LONG_FUNCTION)
        self.assertIn(f"- {COLLABORATOR_ASK} `store/client.go` line 7: `` x := `raw` ``. Cure: Inject Dependency.\n", body)

    def test_a_failure_spanning_lines_names_the_range(self):
        add_failure(self.head, LONG_FUNCTION, 0, 12, "func First(items []int) int {", check="EC-2",
                    ask=REPETITION_ASK, cure="Extract Function.", end_line=20)
        add_failure(self.head, LONG_FUNCTION, 1, 30, "func Second(items []int) int {", check="EC-2",
                    ask=REPETITION_ASK, cure="Extract Function.", end_line=38)
        edit(self.head, "INSERT INTO files(path) VALUES ('second.go')",
             "UPDATE case_failures SET file_id=(SELECT id FROM files WHERE path='second.go') WHERE ordinal=1")
        body = self.rendered(LONG_FUNCTION)
        self.assertIn(f"- {REPETITION_ASK} Lines 12 to 20: `func First(items []int) int {{`. Cure: Extract Function.\n"
                      f"- {REPETITION_ASK} `second.go` lines 30 to 38: `func Second(items []int) int {{`. "
                      "Cure: Extract Function.", body)

    def test_a_failure_names_the_copy_it_repeats(self):
        add_failure(self.head, LONG_FUNCTION, 0, 12, "for _, item := range items {", check="EC-2",
                    ask=REPETITION_ASK, cure="Extract Function.", end_line=20)
        edit(self.head, "INSERT INTO files(path) VALUES ('second.go')",
             "UPDATE case_failures SET repeats_file_id=(SELECT id FROM files WHERE path='second.go'),"
             " repeats_start_line=40, repeats_end_line=48")
        body = self.rendered(LONG_FUNCTION)
        self.assertIn(f"- {REPETITION_ASK} Lines 12 to 20 repeat `second.go` lines 40 to 48: "
                      "`for _, item := range items {`. Cure: Extract Function.\n", body)

    def test_finding_comment_carries_marker_evidence_and_reaction_prompt(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))])
        output = self.run_feedback(pull_request)
        kind, _, comment, state = pull_request.finding(PARAMETERS)
        body = comment["body"]
        self.assertEqual((feedback.Kind.REVIEW, feedback.State.OPEN, 27), (kind, state, comment["line"]))
        self.assertTrue(body.startswith(f"<!-- columbo-feedback case={PARAMETERS} role=finding state=open -->\n"))
        self.assertIn("**Columbo: long-parameter-list** in `fixture.Parameters` (introduced)", body)
        self.assertIn("parameters fixture.Parameters: 5 (limit > 4)", body)
        self.assertIn("**Where to start looking**\n_Starting points for the investigation, not the prescribed fix._\n- ", body)
        self.assertIn("A lead that wouldn't help and code that was already like this are not reasons to dismiss the finding.", body)
        self.assertTrue(body.endswith("React 👎 only if the evidence is wrong or there's nothing worth changing underneath it."))
        self.assertEqual({"head_sha": HEAD_SHA, "skipped": None, "findings": 2,
                          "outcomes": {"created": 2, "updated": 0, "reopened": 0, "cleared": 0}}, self.evidence)
        self.assertIn("Columbo feedback: 2 findings introduced or made worse; 2 created", output)
        self.assertIn("2 created", (self.root / "summary.md").read_text())

    def test_long_evidence_is_truncated_inside_the_comment_limit(self):
        edit(self.head, (f"UPDATE cases SET why=? WHERE id='{PARAMETERS}'", ("🙂" * 40000,)))
        pull_request = FakePullRequest([])
        self.run_feedback(pull_request)
        body = pull_request.finding(PARAMETERS)[2]["body"]
        self.assertLessEqual(len(body), 65536)
        self.assertIn("Truncated", body)
        self.assertIn(feedback.READING_NOTE, body)
        self.assertTrue(body.endswith(feedback.REACTION_PROMPT))

    # Across runs and pushes

    def test_running_twice_on_the_same_commit_writes_nothing_the_second_time(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))])
        self.run_feedback(pull_request)
        self.assertEqual(2, len(pull_request.writes))
        pull_request.writes.clear()
        self.run_feedback(pull_request)
        self.assertEqual([], pull_request.writes)
        self.assertEqual({"created": 0, "updated": 0, "reopened": 0, "cleared": 0}, self.evidence["outcomes"])

    def test_a_changed_finding_edits_its_comment_in_place(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))])
        self.run_feedback(pull_request)
        _, comment_id, _, _ = pull_request.finding(PARAMETERS)
        pull_request.writes.clear()
        edit(self.head, f"UPDATE cases SET verdict='WARN' WHERE id='{PARAMETERS}'")
        self.run_feedback(pull_request, sha="d" * 40)
        self.assertEqual([("edit", "review", comment_id)], pull_request.writes)
        self.assertIn("WARN, case", pull_request.finding(PARAMETERS)[2]["body"])

    def test_a_vanished_case_is_cleared_and_resolved_once(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))])
        self.run_feedback(pull_request)
        _, comment_id, _, _ = pull_request.finding(PARAMETERS)
        later = self.root / "later.sqlite"
        shutil.copyfile(self.head, later)
        rename_case(later, PARAMETERS, "C-0000000002")
        self.run_feedback(pull_request, head=later, sha="d" * 40)
        self.assertEqual(feedback.State.CLEARED, pull_request.finding(PARAMETERS)[3])
        self.assertEqual([f"Cleared in {'d' * 40}."], pull_request.replies_to(comment_id))
        self.assertTrue(pull_request.thread_of(comment_id)["resolved"])
        self.assertEqual(1, self.evidence["outcomes"]["cleared"])
        pull_request.writes.clear()
        self.run_feedback(pull_request, head=later, sha="d" * 40)
        self.assertEqual([], pull_request.writes)

    def test_a_token_that_cannot_resolve_threads_still_clears_once(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))], forbid_resolve=True)
        self.run_feedback(pull_request)
        _, comment_id, _, _ = pull_request.finding(PARAMETERS)
        later = self.root / "later.sqlite"
        shutil.copyfile(self.head, later)
        rename_case(later, PARAMETERS, "C-0000000002")
        output = self.run_feedback(pull_request, head=later, sha="d" * 40)
        self.assertEqual(feedback.State.CLEARING, pull_request.finding(PARAMETERS)[3])
        self.assertEqual([f"Cleared in {'d' * 40}."], pull_request.replies_to(comment_id))
        self.assertFalse(pull_request.thread_of(comment_id)["resolved"])
        self.assertIn("contents: write", output)
        pull_request.writes.clear()
        self.run_feedback(pull_request, head=later, sha="d" * 40)
        self.assertEqual([], pull_request.writes)

    def test_a_thread_left_open_by_a_denied_resolve_closes_once_permission_returns(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))], forbid_resolve=True)
        self.run_feedback(pull_request)
        _, comment_id, _, _ = pull_request.finding(PARAMETERS)
        later = self.root / "later.sqlite"
        shutil.copyfile(self.head, later)
        rename_case(later, PARAMETERS, "C-0000000002")
        self.run_feedback(pull_request, head=later, sha="d" * 40)
        pull_request.forbid_resolve = False
        output = self.run_feedback(pull_request, head=later, sha="e" * 40)
        self.assertTrue(pull_request.thread_of(comment_id)["resolved"])
        self.assertEqual([f"Cleared in {'d' * 40}."], pull_request.replies_to(comment_id))
        self.assertEqual(feedback.State.CLEARED, pull_request.finding(PARAMETERS)[3])
        self.assertNotIn("contents: write", output)
        pull_request.writes.clear()
        self.run_feedback(pull_request, head=later, sha="e" * 40)
        self.assertEqual([], pull_request.writes)

    def test_a_reviewer_reopening_a_cleared_thread_keeps_it_open(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))])
        self.run_feedback(pull_request)
        _, comment_id, _, _ = pull_request.finding(PARAMETERS)
        later = self.root / "later.sqlite"
        shutil.copyfile(self.head, later)
        rename_case(later, PARAMETERS, "C-0000000002")
        self.run_feedback(pull_request, head=later, sha="d" * 40)
        pull_request.thread_of(comment_id)["resolved"] = False
        pull_request.writes.clear()
        self.run_feedback(pull_request, head=later, sha="e" * 40)
        self.assertEqual([], pull_request.writes)
        self.assertFalse(pull_request.thread_of(comment_id)["resolved"])

    def test_a_case_no_longer_made_worse_says_so(self):
        pull_request = FakePullRequest([])
        self.run_feedback(pull_request)
        shutil.copyfile(self.head, self.base)
        _, comment_id, _, _ = pull_request.finding(PARAMETERS)
        self.run_feedback(pull_request, sha="e" * 40)
        self.assertTrue(pull_request.issue[comment_id]["body"].endswith(
            f"No longer made worse by this pull request as of {'e' * 40}."))
        self.assertEqual(feedback.State.CLEARED, pull_request.finding(PARAMETERS)[3])

    def test_a_suppressed_case_is_cleared_as_suppressed(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))])
        self.run_feedback(pull_request)
        _, comment_id, _, _ = pull_request.finding(PARAMETERS)
        edit(self.head, f"UPDATE cases SET suppressed=1 WHERE id='{PARAMETERS}'")
        self.run_feedback(pull_request, sha="f" * 40)
        self.assertEqual([f"Suppressed in {'f' * 40}."], pull_request.replies_to(comment_id))

    def test_a_case_that_returns_reopens_its_one_comment(self):
        pull_request = FakePullRequest([dict(filename="all.go", patch=patch_adding(27))])
        self.run_feedback(pull_request)
        _, comment_id, _, _ = pull_request.finding(PARAMETERS)
        later = self.root / "later.sqlite"
        shutil.copyfile(self.head, later)
        rename_case(later, PARAMETERS, "C-0000000002")
        self.run_feedback(pull_request, head=later, sha="d" * 40)
        self.run_feedback(pull_request, sha="e" * 40)
        kind, reopened_id, _, state = pull_request.finding(PARAMETERS)
        self.assertEqual((comment_id, feedback.State.OPEN), (reopened_id, state))
        self.assertFalse(pull_request.thread_of(comment_id)["resolved"])
        self.assertEqual(f"Reported again in {'e' * 40}.", pull_request.replies_to(comment_id)[-1])
        self.assertEqual(1, self.evidence["outcomes"]["reopened"])
        self.assertEqual(1, sum(1 for value in pull_request.review.values()
                                if (feedback.parse_marker(value["body"]) or ("",))[0] == PARAMETERS))
        pull_request.writes.clear()
        self.run_feedback(pull_request, sha="e" * 40)
        self.assertEqual([], pull_request.writes)

    # When nothing is posted

    def test_unavailable_base_posts_nothing(self):
        pull_request = FakePullRequest([])
        self.run_feedback(pull_request, extra=["--base-status", "unavailable"])
        self.assertEqual(([], []), (self.opened, pull_request.writes))
        self.assertEqual("the base commit could not be analyzed.", self.evidence["skipped"])

    def test_failed_head_analysis_posts_nothing(self):
        pull_request = FakePullRequest([])
        self.run_feedback(pull_request, extra=["--head-exit-code", "2"])
        self.assertEqual(([], []), (self.opened, pull_request.writes))
        self.assertEqual("head analysis failed.", self.evidence["skipped"])

    def test_fork_pull_requests_are_skipped_with_a_warning(self):
        event = json.loads(Path(self.environment["GITHUB_EVENT_PATH"]).read_text())
        event["pull_request"]["head"]["repo"]["full_name"] = "someone/fork"
        Path(self.environment["GITHUB_EVENT_PATH"]).write_text(json.dumps(event))
        pull_request = FakePullRequest([])
        output = self.run_feedback(pull_request)
        self.assertEqual(([], []), (self.opened, pull_request.writes))
        self.assertIn("::warning::Columbo feedback skipped: pull requests from forks", output)

    def test_missing_write_permission_warns_and_succeeds(self):
        pull_request = FakePullRequest([], forbid_writes=True)
        output = self.run_feedback(pull_request)
        self.assertIn("::warning::Columbo feedback needs the pull-requests: write permission", output)
        self.assertEqual("the token cannot write pull request comments.", self.evidence["skipped"])


class RecordingClient:
    def __init__(self):
        self.sent = []

    def rest(self, method, path, payload=None):
        self.sent.append((method, path, payload))
        return {"id": 1}

    def graphql(self, query, variables, write=False):
        self.sent.append((re.search(r"\{\s*(\w+)\(", query).group(1) if write else "query", variables, write))
        return {"repository": {"pullRequest": {"reviewThreads": {
            "pageInfo": {"hasNextPage": False, "endCursor": None}, "nodes": []}}}}


class PullRequestRequestTests(unittest.TestCase):
    def test_requests_match_the_github_api(self):
        client = RecordingClient()
        pull_request = feedback.PullRequest(client, "example/repo", 7, HEAD_SHA)
        pull_request.create_review_comment("line", "a.go", 12)
        pull_request.create_review_comment("file", "a.go")
        pull_request.create_issue_comment("conversation")
        pull_request.edit_comment(feedback.Kind.REVIEW, 5, "edited")
        pull_request.edit_comment(feedback.Kind.ISSUE, 6, "edited")
        pull_request.reply(5, "reply")
        pull_request.set_thread_resolved("T1", True)
        pull_request.set_thread_resolved("T1", False)
        self.assertEqual([
            ("POST", "/repos/example/repo/pulls/7/comments",
             {"body": "line", "commit_id": HEAD_SHA, "path": "a.go", "line": 12, "side": "RIGHT"}),
            ("POST", "/repos/example/repo/pulls/7/comments",
             {"body": "file", "commit_id": HEAD_SHA, "path": "a.go", "subject_type": "file"}),
            ("POST", "/repos/example/repo/issues/7/comments", {"body": "conversation"}),
            ("PATCH", "/repos/example/repo/pulls/comments/5", {"body": "edited"}),
            ("PATCH", "/repos/example/repo/issues/comments/6", {"body": "edited"}),
            ("POST", "/repos/example/repo/pulls/7/comments/5/replies", {"body": "reply"}),
            ("resolveReviewThread", {"id": "T1"}, True),
            ("unresolveReviewThread", {"id": "T1"}, True),
        ], client.sent)

    def test_review_threads_are_read_from_graphql(self):
        client = RecordingClient()
        self.assertEqual([], feedback.PullRequest(client, "example/repo", 7, HEAD_SHA).review_threads())
        self.assertEqual(("query", {"owner": "example", "name": "repo", "number": 7, "cursor": None}, False), client.sent[0])


class Response:
    def __init__(self, body, link=""):
        self.body, self.headers = json.dumps(body).encode(), {"Link": link}

    def __enter__(self):
        return self

    def __exit__(self, *exc):
        return False

    def read(self):
        return self.body


class GitHubClientTests(unittest.TestCase):
    def client(self):
        self.now, self.slept = 0.0, []

        def sleep(seconds):
            self.slept.append(seconds)
            self.now += seconds
        return feedback.GitHubClient("secret-token", sleep=sleep, clock=lambda: self.now)

    def test_writes_are_spaced_a_second_apart_and_reads_are_not(self):
        client = self.client()
        with patch.object(feedback, "urlopen", side_effect=lambda request, timeout: Response({"data": {}})):
            client.rest("POST", "/one", {})
            client.rest("GET", "/read")
            self.now += 0.25
            client.rest("PATCH", "/two", {})
            client.graphql("query", {})
            client.graphql("mutation", {}, write=True)
        self.assertEqual([0.75, 1.0], self.slept)

    def test_pages_follow_next_links(self):
        client = self.client()
        pages = [Response([1, 2], '<https://api.github.com/next?page=2>; rel="next", <https://x/last>; rel="last"'),
                 Response([3])]
        requested = []

        def respond(request, timeout):
            requested.append(request.full_url)
            return pages.pop(0)
        with patch.object(feedback, "urlopen", side_effect=respond):
            self.assertEqual([1, 2, 3], client.pages("/repos/example/repo/pulls/7/files"))
        self.assertEqual(["https://api.github.com/repos/example/repo/pulls/7/files?per_page=100",
                          "https://api.github.com/next?page=2"], requested)

    def test_forbidden_is_a_permission_error_without_the_token(self):
        client = self.client()
        error = HTTPError("https://api.github.com/x", 403, "forbidden", {}, None)
        with patch.object(feedback, "urlopen", side_effect=error):
            with self.assertRaises(feedback.PermissionDenied) as caught:
                client.rest("POST", "/x", {})
        self.assertNotIn("secret-token", str(caught.exception))

    def test_a_rate_limited_403_is_not_a_permission_error(self):
        client = self.client()
        error = HTTPError("https://api.github.com/x", 403, "forbidden", {"Retry-After": "60"}, None)
        with patch.object(feedback, "urlopen", side_effect=error):
            with self.assertRaises(feedback.GitHubError) as caught:
                client.rest("POST", "/x", {})
        self.assertNotIsInstance(caught.exception, feedback.PermissionDenied)

    def test_forbidden_graphql_errors_are_permission_errors(self):
        client = self.client()
        with patch.object(feedback, "urlopen", side_effect=lambda request, timeout: Response(
                {"errors": [{"type": "FORBIDDEN", "message": "Resource not accessible by integration"}]})):
            with self.assertRaises(feedback.PermissionDenied):
                client.graphql("mutation", {}, write=True)


class SwappableParameterFeedbackTests(unittest.TestCase):
    """Follow real source changes through the CLI, snapshots and feedback comparison."""

    @classmethod
    def setUpClass(cls):
        cls.directory = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.directory.cleanup)
        cls.root = Path(cls.directory.name).resolve()
        cls.binary = cls.root / "columbo"
        repository = Path(__file__).resolve().parents[1]
        subprocess.run(["go", "build", "-o", str(cls.binary), "./cmd/columbo"],
                       cwd=repository, check=True, capture_output=True, text=True)

    def snapshot(self, name, source):
        root = self.root / self._testMethodName / name
        root.mkdir(parents=True)
        (root / "go.mod").write_text("module fixture\n\ngo 1.25.1\n")
        (root / "source.go").write_text(source)
        path = root.parent / f"{name}.sqlite"
        run = subprocess.run([str(self.binary), "--staged=false", "--no-history",
                              "--output", str(path), "./..."], cwd=root, text=True, capture_output=True)
        self.assertIn(run.returncode, (0, 1), run.stderr)
        return feedback.read_cases(path, ".")

    @staticmethod
    def pairs(cases):
        return {key: case for key, case in cases.items() if case.smell == "swappable-parameters"}

    @staticmethod
    def duplicate_body(cutoff, factor):
        return f""" total := len(items)
 total += 3
 total *= 2
 total -= 4
 total /= 2
 for _, item := range items {{
  if item > {cutoff} {{ total += item * {factor} }} else {{ total -= item }}
 }}
 if total < 0 {{ return -total }}
 return total
"""

    def test_duplicate_cure_exposes_short_helper_until_its_roles_are_distinct(self):
        before_source = ("package fixture\nfunc First(items []int) int {\n" + self.duplicate_body("7", "2") +
                         "}\nfunc Second(items []int) int {\n" + self.duplicate_body("9", "3") + "}\n")
        callers = "func First(items []int) int {answer := shared(items, 7, 2); return answer}\n" \
                  "func Second(items []int) int {answer := shared(items, 9, 3); return answer}\n"
        after_source = ("package fixture\n" + callers +
                        "func shared(items []int, cutoff, factor int) int {\n" +
                        self.duplicate_body("cutoff", "factor") + "}\n")
        before = self.snapshot("before", before_source)
        after = self.snapshot("after", after_source)
        self.assertTrue(any(case.smell == "duplicate-code" for case in before.values()))
        self.assertFalse(any(case.smell == "duplicate-code" for case in after.values()))
        self.assertEqual({}, self.pairs(before))
        findings = feedback.compare(before, after)
        introduced = [finding for finding in findings if finding.case.smell == "swappable-parameters"]
        self.assertEqual([("fixture.shared", feedback.Change.INTRODUCED)],
                         [(finding.case.symbol, finding.change) for finding in introduced])
        self.assertEqual(["LC-4"], [failure.check for failure in introduced[0].case.failures])
        self.assertIn("cutoff int, factor int", feedback.render(introduced[0]))
        named_source = ("package fixture\ntype Cutoff int\ntype Factor int\n" + callers +
                        "func shared(items []int, cutoff Cutoff, factor Factor) int {\n" +
                        self.duplicate_body("int(cutoff)", "int(factor)") + "}\n")
        object_callers = callers.replace("shared(items, 7, 2)", "shared(items, Settings{Cutoff:7, Factor:2})") \
                                 .replace("shared(items, 9, 3)", "shared(items, Settings{Cutoff:9, Factor:3})")
        object_source = ("package fixture\ntype Settings struct{Cutoff, Factor int}\n" + object_callers +
                         "func shared(items []int, settings Settings) int {\n" +
                         self.duplicate_body("settings.Cutoff", "settings.Factor") + "}\n")
        for name, source in (("named", named_source), ("object", object_source)):
            with self.subTest(name=name):
                fixed = self.snapshot(name, source)
                self.assertEqual({}, self.pairs(fixed))
                self.assertFalse(any(case.smell == "duplicate-code" for case in fixed.values()))

    def test_crossing_the_long_list_limit_keeps_lc4_identity_and_only_more_pairs_worsen(self):
        short = self.snapshot("short", "package fixture\nfunc Transfer(from,to string,count int,ready bool) {}\n")
        long = self.snapshot("long", "package fixture\nfunc Transfer(from,to string,count int,ready bool,body []byte) {}\n")
        more = self.snapshot("more", "package fixture\nfunc Transfer(from,to,memo string,count int,ready bool,body []byte) {}\n")
        unchanged = self.snapshot("unchanged", "package fixture\n\nfunc Transfer(from,to string,count int,ready bool) {}\n")
        self.assertEqual(set(self.pairs(short)), set(self.pairs(long)))
        self.assertEqual([], feedback.compare(self.pairs(short), self.pairs(long)))
        self.assertEqual([], feedback.compare(self.pairs(short), self.pairs(unchanged)))
        findings = feedback.compare(self.pairs(long), self.pairs(more))
        self.assertEqual([feedback.Change.WORSENED], [finding.change for finding in findings])
        self.assertEqual(1, findings[0].base_limit.value)
        self.assertEqual(3, findings[0].case.first_limit.value)
        parameter_case = next(case for case in long.values() if case.smell == "long-parameter-list")
        self.assertFalse(any(failure.check == "LC-4" for failure in parameter_case.failures))


if __name__ == "__main__":
    unittest.main()
