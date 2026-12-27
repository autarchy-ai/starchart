"""Check the Make targets that compare and show the architecture of a change."""

import os
import subprocess
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
# The stand-in for mise records each Starchart call. It gives the error of the first file in
# errors/ whose name is a part of the call. The option -C selects the directory of a call.
STAND_IN = r"""
directory=.
case "$*" in *"env -C .cache/trees/"*) directory=${*#*env -C .cache/trees/}; directory=${directory%% *};; esac
call="$directory ${*##*./cmd/starchart }"
echo "$call" >> calls
for error in errors/*; do
    [ -e "$error" ] || continue
    case "$call" in *"$(basename "$error")"*) cat "$error" >&2; exit 1;; esac
done
echo "report of $call"
"""


class TargetCase(unittest.TestCase):
    """Run the Makefile in a small Git history: base, then one commit on each of dev and topic."""

    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        (self.root / "mise.sh").write_text(STAND_IN, encoding="utf-8")
        (self.root / "errors").mkdir()
        self.git("init", "--quiet", "--initial-branch=dev")
        self.git("config", "user.name", "Test")
        self.git("config", "user.email", "test@example.invalid")
        self.git("config", "commit.gpgsign", "false")
        self.base = self.commit("base.txt")
        self.git("switch", "--quiet", "--create", "topic")
        self.head = self.commit("two words.txt")
        self.git("switch", "--quiet", "dev")
        self.commit("later.txt")
        self.git("switch", "--quiet", "topic")

    def git(self, *args):
        return subprocess.run(
            ["git", *args], cwd=self.root, capture_output=True, text=True, check=True
        ).stdout.strip()

    def commit(self, name):
        (self.root / name).touch()
        self.git("add", "--", name)
        self.git("commit", "--quiet", "-m", name)
        return self.git("rev-parse", "HEAD")

    def fail_call(self, part, message="starchart: error"):
        (self.root / "errors" / part).write_text(message + "\n", encoding="utf-8")

    def make(self, target, base="dev"):
        # CI sets BASE_REV for make ci-check, which runs these tests.
        inherited = {"BASE_REV", "MAKEFLAGS", "MFLAGS", "MAKEOVERRIDES", "MAKELEVEL"}
        environment = {name: value for name, value in os.environ.items() if name not in inherited}
        return subprocess.run(
            ["make", "-f", str(ROOT / "Makefile"), target, "MISE=sh mise.sh"],
            cwd=self.root, env=environment | {"BASE_REV": base}, capture_output=True, text=True, check=False,
        )

    def calls(self):
        path = self.root / "calls"
        return path.read_text(encoding="utf-8").splitlines() if path.exists() else []

    def cached(self, name):
        return (self.root / ".cache" / name).read_text(encoding="utf-8")


class MetricsTest(TargetCase):
    COMPARE = ". inspect -components -base .cache/base-components.json"
    CURRENT = ". inspect -components"

    def setUp(self):
        super().setUp()
        self.base_call = f"{self.base} inspect -components -json"

    def test_merge_base_is_compared_with_the_working_tree(self):
        partial = self.root / ".cache" / "trees" / self.base / "base.txt"
        partial.parent.mkdir(parents=True)
        partial.write_text("partial", encoding="utf-8")
        result = self.make("metrics")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.calls(), [self.base_call, self.COMPARE])
        self.assertIn(f"report of {self.COMPARE}\n", result.stdout)
        self.assertEqual(self.cached("base-components.json"), f"report of {self.base_call}\n")
        self.assertEqual([path.name for path in partial.parent.iterdir()], ["base.txt"])
        self.assertEqual(partial.read_text(encoding="utf-8"), "")

    def test_invalid_base_revision_stops_before_starchart(self):
        for base in ("no-such-revision", "--fork-point"):
            with self.subTest(base=base):
                self.assertIn("Error 128", self.make("metrics", base).stderr)
                self.assertEqual(self.calls(), [])

    def test_failed_base_report_fails(self):
        self.fail_call("-json")
        self.assertNotEqual(self.make("metrics").returncode, 0)
        self.assertEqual(self.calls(), [self.base_call])

    def test_incomplete_current_report_fails(self):
        self.fail_call("-base", "starchart: current report is incomplete: unknown tags")
        result = self.make("metrics")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("unknown tags", result.stderr)
        self.assertEqual(self.calls(), [self.base_call, self.COMPARE])

    def test_incompatible_base_gives_the_current_report(self):
        self.fail_call("-base", "starchart: base report is incompatible: different module")
        result = self.make("metrics")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("different module", result.stderr)
        self.assertIn(f"report of {self.CURRENT}\n", result.stdout)
        self.assertEqual(self.calls(), [self.base_call, self.COMPARE, self.CURRENT])


class ImpactTest(TargetCase):
    def snapshots(self):
        return [
            f"{self.base} inspect -snapshot {self.base} -model architecture/model.yaml",
            f"{self.head} inspect -snapshot {self.head} -model architecture/model.yaml",
        ]

    def test_commits_and_changed_names_reach_the_comparison(self):
        result = self.make("impact")
        self.assertEqual(result.returncode, 0, result.stderr)
        compare = (
            ". inspect -impact -base .cache/base-snapshot.json -head .cache/head-snapshot.json "
            f"-revisions {self.base}:{self.head} -changes .cache/changes"
        )
        self.assertEqual(self.calls(), [*self.snapshots(), compare])
        self.assertIn(f"report of {compare}\n", result.stdout)
        self.assertEqual(self.cached("changes"), "two words.txt\0")
        names = sorted(path.name for path in (self.root / ".cache" / "trees" / self.head).iterdir())
        self.assertEqual(names, ["base.txt", "two words.txt"])

    def test_failed_snapshot_stops_the_comparison(self):
        self.fail_call(f"{self.head} inspect -snapshot")
        self.assertNotEqual(self.make("impact").returncode, 0)
        self.assertEqual(self.calls(), self.snapshots())

    def test_equal_commits_give_a_message(self):
        result = self.make("impact", "topic")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("no commit after the merge base", result.stderr)
        self.assertEqual(self.calls(), [])


class CacheTest(TargetCase):
    def test_tracked_cache_path_stops_each_target(self):
        for link in (".cache", f".cache/trees/{self.base}", ".CACHE/architecture.html"):
            with self.subTest(link=link), tempfile.TemporaryDirectory() as outside:
                path = self.root / link
                path.parent.mkdir(parents=True, exist_ok=True)
                path.symlink_to(outside, target_is_directory=True)
                self.git("add", "--force", "--", link)
                for target in ("arch", "metrics", "impact", "views"):
                    result = self.make(target)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("Git must not track files in .cache", result.stderr)
                self.assertEqual(list(Path(outside).iterdir()), [])
                self.assertEqual(self.calls(), [])
                self.git("rm", "--quiet", "--cached", "--", link)
                path.unlink()


class ViewsTest(TargetCase):
    def test_both_views_are_written(self):
        result = self.make("views")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.cached("architecture.html"), "report of . view -observed\n")
        self.assertEqual(self.cached("architecture.json"), "report of . view -observed -format json\n")

    def test_failed_html_view_fails(self):
        self.fail_call("view -observed")
        self.assertNotEqual(self.make("views").returncode, 0)
        self.assertEqual(self.calls(), [". view -observed"])

    def test_failed_json_view_fails(self):
        self.fail_call("-format json")
        self.assertNotEqual(self.make("views").returncode, 0)
        self.assertEqual(self.calls(), [". view -observed", ". view -observed -format json"])


if __name__ == "__main__":
    unittest.main()
