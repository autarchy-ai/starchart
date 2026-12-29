"""The CI example in docs/check-module.md permits old component cycles and rejects new ones."""

import os
import re
import subprocess
import tempfile
import unittest
from pathlib import Path

import yaml


ROOT = Path(__file__).resolve().parents[1]
MODEL = """\
version: 1
module: example.com/m
system: {id: m, name: M, description: A system.}
people: []
external_systems: []
relationships: []
containers:
  - {id: app, name: App, technology: Go, description: The application.}
layers:
  - {id: core, directory: internal, description: The core., uses: [], external: []}
components:
  - {id: a, containers: [app], description: Part a., packages: [example.com/m/internal/a, example.com/m/internal/a/types]}
  - {id: b, containers: [app], description: Part b., packages: [example.com/m/internal/b]}
  - {id: c, containers: [app], description: Part c., packages: [example.com/m/internal/c]}
test_modules: []
rules: []
"""


def example():
    """Return the documented workflow."""
    text = (ROOT / "docs/check-module.md").read_text(encoding="utf-8")
    section = text.split("### Reject new component cycles in CI\n", 1)[1]
    return yaml.safe_load(re.search(r"```yaml\n(.*?)```", section, re.DOTALL).group(1))


class CycleExampleTest(unittest.TestCase):
    """Run the last step of the example on the merge commit of a pull request."""

    @classmethod
    def setUpClass(cls):
        directory = tempfile.TemporaryDirectory()
        cls.addClassCleanup(directory.cleanup)
        cls.bin = directory.name
        subprocess.run(["go", "build", "-o", Path(cls.bin) / "starchart", "./cmd/starchart"], cwd=ROOT, check=True)

    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.temp = self.enterContext(tempfile.TemporaryDirectory())
        self.git("init", "--quiet", "--initial-branch=main")
        self.git("config", "user.name", "Test")
        self.git("config", "user.email", "test@example.invalid")
        self.git("config", "commit.gpgsign", "false")
        self.write("go.mod", "module example.com/m\n\ngo 1.27.0\n")
        self.write("architecture/model.yaml", MODEL)
        self.package("a", "b")
        self.package("a/types")
        self.package("b", "a/types")
        self.package("c")

    def git(self, *args):
        subprocess.run(["git", *args], cwd=self.root, capture_output=True, check=True)

    def write(self, name, text):
        path = self.root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def package(self, name, *imports):
        lines = [f"package {name.rsplit('/', maxsplit=1)[-1]}", *(f'import _ "example.com/m/internal/{i}"' for i in imports)]
        self.write(f"internal/{name}/{name.rsplit('/', maxsplit=1)[-1]}.go", "\n".join(lines) + "\n")

    def commit(self, message):
        self.git("add", "--all")
        self.git("commit", "--quiet", "--allow-empty", "-m", message)

    def check(self, change):
        """Merge the change as GitHub does for a pull request, then run the documented step."""
        self.commit("base")
        self.git("switch", "--quiet", "--create", "topic")
        change()
        self.commit("change")
        self.git("switch", "--quiet", "main")
        self.git("merge", "--quiet", "--no-ff", "-m", "merge", "topic")
        step = example()["jobs"]["cycles"]["steps"][-1]
        environment = os.environ | step["env"] | {
            "PATH": f"{self.bin}{os.pathsep}{os.environ['PATH']}", "RUNNER_TEMP": self.temp,
            "GOFLAGS": "", "GOPROXY": "off", "GOWORK": "off",
        }
        return subprocess.run(
            ["bash", "-e", "-c", step["run"]],
            cwd=self.root, env=environment, capture_output=True, text=True, check=False,
        )

    def test_old_cycle_passes(self):
        # The base cycle of a and b stays, and c only uses it.
        result = self.check(lambda: self.package("c", "a"))
        self.assertEqual((result.returncode, result.stdout.count("cycleChange")), (0, 1), result.stderr)
        self.assertIn('cycleChange "existing" cause=null\n', result.stdout)

    def test_larger_cycle_fails(self):
        def change():
            self.package("b", "a/types", "c")
            self.package("c", "a/types")

        result = self.check(change)
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertIn('cycleChange "expanded" cause="code"\n', result.stdout)
        self.assertTrue(result.stderr.endswith("starchart inspect: component cycles are new or expanded\n"), result.stderr)

    def test_base_without_a_model_fails(self):
        (self.root / "architecture/model.yaml").unlink()
        result = self.check(lambda: self.write("architecture/model.yaml", MODEL))
        self.assertEqual(result.returncode, 1, result.stderr)
        self.assertNotIn("query", result.stdout)
        self.assertIn("starchart inspect: cannot read architecture/model.yaml\n", result.stderr)

    def test_tracked_link_does_not_redirect_the_report(self):
        outside = Path(self.temp) / "outside"
        outside.write_text("unchanged", encoding="utf-8")
        result = self.check(lambda: (self.root / "base-components.json").symlink_to(outside))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(outside.read_text(encoding="utf-8"), "unchanged")

    def test_least_privilege(self):
        workflow = example()
        # PyYAML reads the key "on" as true.
        self.assertEqual((workflow[True], workflow["permissions"]), ("pull_request", {"contents": "read"}))
        checkout = workflow["jobs"]["cycles"]["steps"][0]["with"]
        self.assertEqual(checkout, {"fetch-depth": 2, "persist-credentials": False})


if __name__ == "__main__":
    unittest.main()
