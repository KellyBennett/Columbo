"""Exercise the action's shell runner with controlled build and analysis outcomes."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest

RUNNER = Path(__file__).with_name('run-action.sh').resolve()


class ActionRunnerTests(unittest.TestCase):
    def run_case(self, analysis_exit, build_failures=0, staged=None):
        with tempfile.TemporaryDirectory(prefix='columbo action ') as directory:
            root = Path(directory)
            (root / 'module').mkdir()
            analyzer = root / 'analyzer'
            analyzer.write_text('#!/bin/bash\n'
                                'test "$PWD" = "$GITHUB_WORKSPACE/module" || exit 2\n'
                                'test "$1" = --output || exit 2\n'
                                'test "$3" = --config || exit 2\n'
                                'test "$4" = "settings with spaces.yml" || exit 2\n'
                                'test "$5" = "--staged=${EXPECTED_STAGED}" || exit 2\n'
                                'test "$6" = ./... || exit 2\n'
                                'test "$#" = 6 || exit 2\n'
                                'echo analysis >> "$ANALYSIS_CALLS"\n'
                                'printf evidence > "$2"\n'
                                'echo "analysis completed"\n'
                                f'exit {analysis_exit}\n')
            analyzer.chmod(0o755)
            go = root / 'go'
            go.write_text('#!/bin/bash\n'
                          'if [[ "$1" == version ]]; then echo "go version test"; exit 0; fi\n'
                          'echo build >> "$BUILD_CALLS"\n'
                          'if (( $(wc -l < "$BUILD_CALLS") <= BUILD_FAILURES )); then\n'
                          '  echo "build failed"; exit 1\n'
                          'fi\n'
                          'cp "$FAKE_ANALYZER" "$5"\n')
            go.chmod(0o755)
            output = root / 'outputs'
            build_calls = root / 'build-calls'
            analysis_calls = root / 'analysis-calls'
            env = dict(os.environ, PATH=f'{root}:{os.environ["PATH"]}',
                       RUNNER_TEMP=str(root), GITHUB_OUTPUT=str(output),
                       GITHUB_SHA='abc', GITHUB_ACTION_PATH=str(root),
                       GITHUB_WORKSPACE=str(root), COLUMBO_WORKING_DIRECTORY='module',
                       COLUMBO_CONFIG='settings with spaces.yml', FAKE_ANALYZER=str(analyzer),
                       BUILD_CALLS=str(build_calls), ANALYSIS_CALLS=str(analysis_calls),
                       BUILD_FAILURES=str(build_failures),
                       EXPECTED_STAGED='true' if staged is None else str(staged).lower())
            env.pop('COLUMBO_STAGED', None)
            if staged is not None:
                env['COLUMBO_STAGED'] = str(staged).lower()
            result = subprocess.run(['bash', str(RUNNER)], env=env, capture_output=True, text=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            outputs = dict(line.split('=', 1) for line in output.read_text().splitlines())
            evidence = Path(outputs['evidence'])
            built = build_failures < 2
            expected = analysis_exit if built else 2
            self.assertEqual(build_calls.read_text().splitlines(), ['build'] * (1 if not build_failures else 2))
            self.assertEqual(analysis_calls.read_text().splitlines() if analysis_calls.exists() else [],
                             ['analysis'] if built else [])
            self.assertEqual(outputs['exit-code'], str(expected))
            self.assertEqual((evidence / 'exit-status.txt').read_text(), f'{expected}\n')
            self.assertTrue((evidence / 'provenance.txt').exists())
            build_log = (evidence / 'build.txt').read_text()
            self.assertEqual(build_log.count('build failed'), min(build_failures, 2))
            self.assertEqual((evidence / 'report.sqlite').exists(), built)
            self.assertFalse((evidence / 'columbo').exists())
            if built:
                self.assertIn('analysis completed', (evidence / 'report.txt').read_text())
                analyzer_output = Path(outputs['analyzer'])
                self.assertTrue(os.access(analyzer_output, os.X_OK))
                self.assertNotIn(evidence, analyzer_output.parents)
            else:
                self.assertNotIn('analyzer', outputs)

    def test_default_staged_mode_is_forwarded(self):
        self.run_case(1)

    def test_explicit_staged_mode_is_forwarded(self):
        self.run_case(1, staged=True)

    def test_diagnostic_mode_is_forwarded(self):
        self.run_case(1, staged=False)

    def test_action_declares_staged_default(self):
        action = RUNNER.parent.parent / 'action.yml'
        self.assertRegex(action.read_text(), r"(?m)^  staged:\n    description: [^\n]+\n    default: 'true'$")

    def test_feedback_is_off_by_default_and_cannot_fail_the_job(self):
        action = (RUNNER.parent.parent / 'action.yml').read_text()
        self.assertRegex(action, r"(?m)^  feedback:\n    description: [^\n]+\n    default: 'false'$")
        for step in ('Analyze the pull request base for feedback',
                     'Comment on findings the pull request introduced or made worse'):
            block = action.split(f'- name: {step}\n', 1)[1].split('    - ', 1)[0]
            self.assertIn("inputs.feedback == 'true' && github.event_name == 'pull_request'", block)
            self.assertIn('continue-on-error: true', block)

    def test_clean_analysis(self):
        self.run_case(0)

    def test_findings_still_leave_evidence_for_publishing(self):
        self.run_case(1)

    def test_analysis_error_is_preserved(self):
        self.run_case(2)

    def test_build_recovers_after_one_failed_attempt(self):
        self.run_case(0, build_failures=1)

    def test_second_build_failure_records_error_without_snapshot(self):
        self.run_case(0, build_failures=2)


if __name__ == '__main__':
    unittest.main()
