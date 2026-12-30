"""The configuration check accepts this repository, in a fork too."""

import io
import os
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import yaml

from scripts import check_config
from scripts.check_config import main


class CheckConfigTest(unittest.TestCase):
    """Run the configuration check on the repository files."""

    def test_repository_configuration_passes(self):
        with patch.object(sys, "stdout", io.StringIO()) as output:
            main()
        self.assertIn("Validated", output.getvalue())

    def test_html_templates_are_analyzed(self):
        properties = dict(
            line.split("=", 1)
            for line in (check_config.ROOT / "sonar-project.properties").read_text().splitlines()
            if line and not line.startswith("#")
        )
        self.assertIn(".tmpl", properties.get("sonar.html.file.suffixes", "").split(","))
        self.assertEqual("OpenRAE_go-rae-archcheck", properties["sonar.projectKey"])

    def test_required_check_needs_the_mutation_tests(self):
        workflow = yaml.safe_load((check_config.ROOT / ".github/workflows/ci.yml").read_text(encoding="utf-8"))
        check = workflow["jobs"]["check"]
        self.assertEqual("mutation", check["needs"])
        self.assertEqual("always()", check["if"])
        self.assertEqual("exit 1", check["steps"][0]["run"])
        self.assertEqual(
            "needs.mutation.result != 'success' && needs.mutation.result != 'skipped'", check["steps"][0]["if"]
        )

    def test_mutation_jobs_test_each_file_one_time(self):
        listing = subprocess.check_output(["git", "ls-files", "*.go"], cwd=check_config.ROOT, text=True)
        files = [name for name in listing.splitlines() if not name.endswith("_test.go")]
        tested = []
        for shard in range(12):
            command = ["make", "--silent", "shard-exclusions", f"SHARD={shard}", "SHARDS=12"]
            patterns = subprocess.check_output(command, cwd=check_config.ROOT, text=True).split(",")
            tested += [name for name in files if not any(re.search(pattern, name) for pattern in patterns)]
        self.assertEqual(sorted(files), sorted(tested))
        everything = subprocess.check_output(["make", "--silent", "shard-exclusions"], cwd=check_config.ROOT, text=True)
        self.assertEqual("", everything)

    def test_fork_identity_passes(self):
        with patch.dict(os.environ, {"GITHUB_REPOSITORY": "someone/fork"}), \
                patch.object(sys, "stdout", io.StringIO()) as output:
            main()
        self.assertIn("Validated", output.getvalue())

    def test_ground_control_files_are_not_needed(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            shutil.copytree(check_config.ROOT / ".github", root / ".github")
            with patch.object(check_config, "ROOT", root), \
                    patch.object(sys, "stdout", io.StringIO()) as output:
                main()
        self.assertIn("Validated", output.getvalue())


if __name__ == "__main__":
    unittest.main()
