"""Check that make security gives govulncheck the go command that go.mod selects."""

import os
import subprocess
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
# The stand-in for mise answers go env GOROOT and accepts every other command.
MISE = 'case "$*" in "exec -- go env GOROOT") echo "$PWD/selected go";; esac\n'
# The stand-in for govulncheck starts the first go command in PATH, as the package loader does.
GOVULNCHECK = '#!/bin/sh\n[ "$*" = ./... ] && go\n'


class SecurityTest(unittest.TestCase):
    """Run the Makefile with stand-ins for the tools and an older go command first in PATH."""

    def test_govulncheck_starts_the_selected_go_command(self):
        root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        subprocess.run(["git", "init", "--quiet"], cwd=root, check=True)
        files = {
            "mise.sh": MISE,
            "govulncheck": GOVULNCHECK,
            "older/go": "#!/bin/sh\necho older go\nexit 1\n",
            "selected go/bin/go": '#!/bin/sh\necho "selected go: $GOROOT"\n',
            "tools/go.mod": "",
            "tools/go.sum": "",
        }
        for name, content in files.items():
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(content, encoding="utf-8")
            path.chmod(0o700)
        # make config runs this test, so make sets these variables.
        inherited = {"MAKEFLAGS", "MFLAGS", "MAKEOVERRIDES", "MAKELEVEL"}
        environment = {name: value for name, value in os.environ.items() if name not in inherited}
        environment |= {"PATH": f"{root / 'older'}{os.pathsep}{os.environ['PATH']}", "GOROOT": "older"}
        result = subprocess.run(
            ["make", "-f", str(ROOT / "Makefile"), "security", "MISE=sh mise.sh", "GOVULNCHECK=./govulncheck"],
            cwd=root, env=environment, capture_output=True, text=True, check=False,
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertEqual(result.stdout.splitlines()[-1], f"selected go: {root.resolve()}/selected go")
