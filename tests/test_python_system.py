"""The system check accepts the reports of the Python producer."""

import hashlib
import json
import os
import platform
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
SHOP, STOCK, ORDERS = "a" * 40, "b" * 40, "c" * 40
MODEL = """\
version: "1"
units:
  - {id: shop, repo: team/shop, language: python, root: shop}
  - {id: stock, repo: team/stock, language: python, root: stock}
  - {id: orders, repo: team/orders, language: go, root: example.org/orders}
interfaces:
  - {owner: stock, id: read, imports: [stock.api]}
  - {owner: orders, id: http, service: contracts/orders/v1}
permissions:
  - {consumer: shop, provider: stock, interface: read}
services:
  - {consumer: shop, provider: orders, interface: http}
"""
# The Go producer is a separate part, so this report is a fixture.
ORDERS_REPORT = {
    "version": "2", "producer": {"name": "fixture", "version": "1"}, "unit": "orders", "root": "example.org/orders", "revision": ORDERS,
    "scope": {"language": "go", "goVersion": "go1.27.5", "goos": "linux", "goarch": "amd64", "tags": [], "cgo": False, "tests": True},
    "coverage": {"status": "complete", "gaps": []}, "imports": [],
}
SERVICE = {"consumer": "shop", "provider": "orders", "interface": "http", "service": "contracts/orders/v1"}


class PythonSystemTest(unittest.TestCase):
    """Run both commands on two Python packages and one Go service."""

    @classmethod
    def setUpClass(cls):
        directory = tempfile.TemporaryDirectory()
        cls.addClassCleanup(directory.cleanup)
        cls.starchart = Path(directory.name) / "starchart"
        subprocess.run(["go", "build", "-o", cls.starchart, "./cmd/starchart"], cwd=ROOT, check=True)

    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        for package in ("shop", "stock"):
            (self.root / package).mkdir()
            (self.root / package / "__init__.py").touch()
        for module in ("api", "private"):
            (self.root / "stock" / f"{module}.py").touch()
        self.write_model(MODEL)
        (self.root / "orders.json").write_text(json.dumps(ORDERS_REPORT), encoding="utf-8")

    def write_model(self, model):
        (self.root / "system.yaml").write_text(model, encoding="utf-8")

    def produce(self, package, commit, *args, unit=None):
        unit = unit or package
        result = subprocess.run(
            [sys.executable, ROOT / "producers/starchart_python.py",
             "--package", package, "--unit", unit, "--revision", commit, *args],
            cwd=self.root, capture_output=True, text=True, check=False,
        )
        self.assertEqual((result.returncode, result.stderr), (0, ""))
        (self.root / f"{unit}.json").write_text(result.stdout, encoding="utf-8")

    def check(self, client, *producer_args, bind=True, scopes=None):
        (self.root / "shop/client.py").write_text(client, encoding="utf-8")
        self.produce("shop", SHOP, *producer_args)
        self.produce("stock", STOCK)
        binding = {"consumer": "shop", "provider": "stock", "resolution": {
            "kind": "python", "package": "stock", "detail": "exact", "revision": STOCK}}
        args = ["-bind", json.dumps(binding)] if bind else []
        for unit, commit in (("shop", SHOP), ("stock", STOCK), ("orders", ORDERS)):
            args += ["-report", f"{unit}={unit}.json", "-expect", f"{unit}={commit}"]
        for unit, scope in (scopes or {}).items():
            args += ["-expect-scope", f"{unit}={json.dumps(scope)}"]
        return self.compare(*args)

    def compare(self, *args):
        result = subprocess.run(
            [self.starchart, "system", "-model", "system.yaml", "-format", "json", *args],
            cwd=self.root, capture_output=True, text=True, check=False,
        )
        self.assertEqual(result.stderr, "")
        return result.returncode, json.loads(result.stdout)

    def test_public_import_and_declared_service(self):
        status, result = self.check("import json, urllib.request\nfrom stock import api\n", "--provider", f"stock={STOCK}")
        self.assertEqual((status, result["findings"], result["gaps"]), (0, [], []))
        self.assertEqual([(i["target"], i["interface"], i["decision"]) for i in result["imports"]],
                         [("stock.api", "read", "allow")])
        self.assertEqual(result["services"], [SERVICE])

    def test_expected_scopes(self):
        python = {"language": "python", "interpreter": platform.python_version(), "platform": sys.platform, "tests": True}
        scopes = {"shop": python, "stock": python, "orders": ORDERS_REPORT["scope"]}
        client = "from stock import api\n"
        status, result = self.check(client, "--provider", f"stock={STOCK}", scopes=scopes)
        self.assertEqual((status, result["gaps"], len(result["imports"])), (0, [], 1))
        other = python | {"platform": "other"}
        status, result = self.check(client, "--provider", f"stock={STOCK}", scopes=scopes | {"shop": other})
        self.assertEqual((status, result["imports"]), (1, []))
        self.assertEqual([(g["rule"], g["unit"], g["expectedScope"], g["actualScope"]) for g in result["gaps"]],
                         [("scope-mismatch", "shop", other, python)])

    def test_report_of_other_package(self):
        (self.root / "other").mkdir()
        (self.root / "other/__init__.py").touch()
        self.write_model('version: "1"\nunits: [{id: stock, repo: team/stock, language: python, root: stock}]\n'
                         "interfaces: []\npermissions: []\nservices: []\n")
        for package, status, gaps in (("stock", 0, []), ("other", 1, [("root-mismatch", "stock")])):
            with self.subTest(package):
                self.produce(package, STOCK, unit="stock")
                text = (self.root / "stock.json").read_text(encoding="utf-8")
                self.assertEqual(json.loads(text)["imports"], [])
                for directory in (self.root, self.root.resolve()):
                    self.assertNotIn(str(directory), text)
                result = self.compare("-report", "stock=stock.json", "-expect", f"stock={STOCK}")
                self.assertEqual((result[0], [(g["rule"], g["unit"]) for g in result[1]["gaps"]]), (status, gaps))

    def test_private_import(self):
        status, result = self.check("\nfrom stock import private\n", "--provider", f"stock={STOCK}")
        self.assertEqual((status, result["gaps"]), (1, []))
        self.assertEqual([(f["rule"], f["observation"]["target"], f["observation"]["site"]) for f in result["findings"]],
                         [("private-import", "stock.private", {"path": "shop/client.py", "line": 2, "column": 1})])

    def test_collapsed_provider(self):
        status, result = self.check("import stock.api\n", bind=False)
        self.assertEqual((status, result["imports"]), (1, []))
        self.assertEqual(result["gaps"], [{
            "rule": "insufficient-detail", "unit": "shop", "provider": "stock",
            "site": {"path": "shop/client.py", "line": 1, "column": 1},
            "message": "The comparison lacks valid evidence.",
            "fix": "Supply a report with exact import targets for the provider.",
        }])

    def test_stale_provider(self):
        status, result = self.check("import stock.api\n", "--provider", f"stock={'d' * 40}")
        self.assertEqual((status, result["imports"]), (1, []))
        self.assertIn("revision-mismatch", [gap["rule"] for gap in result["gaps"]])

    def test_http_import_is_no_service_evidence(self):
        client = "import http.client\nimport importlib\nimportlib.import_module('stock.private')\n"
        status, result = self.check(client, bind=False)
        self.assertEqual((status, result["imports"], result["findings"], result["gaps"]), (0, [], [], []))
        self.assertEqual(result["services"], [SERVICE])

    def test_numbered_migration(self):
        migrations = self.root / "shop/migrations"
        migrations.mkdir()
        (migrations / "__init__.py").touch()
        (migrations / "0001_initial.py").write_text("import datetime\nfrom stock import api\n", encoding="utf-8")
        status, result = self.check("", "--provider", f"stock={STOCK}")
        self.assertEqual((status, result["findings"], result["gaps"]), (0, [], []))
        self.assertEqual(
            [(i["source"], i["target"], i["interface"], i["decision"], i["site"]) for i in result["imports"]],
            [("shop.migrations", "stock.api", "read", "allow",
              {"path": "shop/migrations/0001_initial.py", "line": 2, "column": 1})],
        )

    def test_private_import_in_numbered_migration(self):
        migrations = self.root / "shop/migrations"
        migrations.mkdir()
        (migrations / "__init__.py").touch()
        (migrations / "0001_initial.py").write_text("\nfrom stock import private\n", encoding="utf-8")
        status, result = self.check("", "--provider", f"stock={STOCK}")
        self.assertEqual((status, result["gaps"]), (1, []))
        self.assertEqual(
            [(f["rule"], f["observation"]["source"], f["observation"]["target"], f["observation"]["site"])
             for f in result["findings"]],
            [("private-import", "shop.migrations", "stock.private",
              {"path": "shop/migrations/0001_initial.py", "line": 2, "column": 1})],
        )


CONTRACT = """\
openapi: 3.1.0
info: {title: Orders, version: "1"}
paths:
  /orders:
    get: {operationId: listOrders, responses: {"200": {description: All orders}}}
    delete: {operationId: purgeOrders, responses: {"204": {description: No orders}}}
"""
OPERATIONS_MODEL = """\
version: "2"
units:
  - {id: shop, repo: team/shop, language: python, root: shop}
  - {id: orders, repo: team/orders, language: go, root: example.org/orders}
interfaces:
  - {owner: orders, id: http, service: contracts/orders/v1, operations: [listOrders, getOrder]}
permissions:
  - {consumer: shop, provider: orders, interface: http}
services:
  - {consumer: shop, provider: orders, interface: http, operations: [listOrders]}
"""


class ServiceOperationTest(unittest.TestCase):
    """Compare a Go provider and a Python consumer that have separate source trees."""

    @classmethod
    def setUpClass(cls):
        root = Path(cls.enterClassContext(tempfile.TemporaryDirectory()))
        starchart = root / "starchart"
        cls.root, cls.starchart = root, starchart
        subprocess.run(["go", "build", "-o", starchart, "./cmd/starchart"], cwd=ROOT, check=True)
        consumer, provider = root / "consumer", root / "provider"
        (consumer / "shop").mkdir(parents=True)
        (consumer / "shop/__init__.py").write_text("import urllib.request\n", encoding="utf-8")
        provider.mkdir()
        (provider / "go.mod").write_text("module example.org/orders\n\ngo 1.27\n", encoding="utf-8")
        (provider / "main.go").write_text('package main\n\nimport "net/http"\n\nfunc main() { _ = http.NewServeMux() }\n',
                                          encoding="utf-8")
        (provider / "openapi.yaml").write_text(CONTRACT, encoding="utf-8")
        cls.report("shop.json", consumer, sys.executable, ROOT / "producers/starchart_python.py",
                   "--package", "shop", "--unit", "shop", "--revision", SHOP)
        cls.report("orders.json", provider, starchart, "inspect", "-report", "orders", "-revision", ORDERS)

    @classmethod
    def report(cls, name, directory, *command):
        build = {**os.environ, "GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "0"}
        result = subprocess.run(command, cwd=directory, env=build, capture_output=True, text=True, check=True)
        (cls.root / name).write_text(result.stdout, encoding="utf-8")

    def check(self, model):
        (self.root / "system.yaml").write_text(model, encoding="utf-8")
        result = subprocess.run(
            [self.starchart, "system", "-model", "system.yaml", "-format", "json",
             "-report", "shop=shop.json", "-report", "orders=orders.json",
             "-expect", f"shop={SHOP}", "-expect", f"orders={ORDERS}",
             "-contract", "contracts/orders/v1=provider/openapi.yaml"],
            cwd=self.root, capture_output=True, text=True, check=False,
        )
        self.assertEqual(result.stderr, "")
        return result.returncode, json.loads(result.stdout)

    def requirement(self, operation, decision):
        digest = hashlib.sha256(CONTRACT.encode()).hexdigest()
        return {"consumer": "shop", "provider": "orders", "consumerRevision": SHOP, "providerRevision": ORDERS,
                "interface": "http", "contract": "contracts/orders/v1", "contractRevision": f"sha256:{digest}",
                "operation": operation, "decision": decision}

    def test_public_operation(self):
        status, result = self.check(OPERATIONS_MODEL)
        self.assertEqual((status, result["findings"], result["gaps"]), (0, [], []))
        self.assertEqual(result["requirements"], [self.requirement("listOrders", "allow")])
        self.assertEqual((result["imports"], result["services"]), ([], [SERVICE]))

    def test_denied_operations(self):
        required = "operations: [listOrders]}"
        permission = "permissions:\n  - {consumer: shop, provider: orders, interface: http}"
        for rule, operation, model in (
            ("missing-operation", "getOrder", OPERATIONS_MODEL.replace(required, "operations: [getOrder]}")),
            ("private-operation", "purgeOrders", OPERATIONS_MODEL.replace(required, "operations: [purgeOrders]}")),
            ("missing-permission", "listOrders", OPERATIONS_MODEL.replace(permission, "permissions: []")),
        ):
            with self.subTest(rule):
                status, result = self.check(model)
                self.assertEqual((status, result["gaps"]), (1, []))
                self.assertEqual([(f["rule"], f["requirement"]) for f in result["findings"]],
                                 [(rule, self.requirement(operation, "deny"))])
                self.assertTrue(result["findings"][0]["fix"])


if __name__ == "__main__":
    unittest.main()
