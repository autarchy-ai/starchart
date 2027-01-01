"""The system check accepts the reports of the Python producer."""

import hashlib
import http.server
import json
import os
import platform
import subprocess
import sys
import tempfile
import threading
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
    "version": "1", "producer": {"name": "fixture", "version": "1"}, "unit": "orders", "revision": ORDERS,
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
        (self.root / "system.yaml").write_text(MODEL, encoding="utf-8")
        (self.root / "orders.json").write_text(json.dumps(ORDERS_REPORT), encoding="utf-8")

    def produce(self, package, commit, *args):
        result = subprocess.run(
            [sys.executable, ROOT / "producers/starchart_python.py",
             "--package", package, "--unit", package, "--revision", commit, *args],
            cwd=self.root, capture_output=True, text=True, check=False,
        )
        self.assertEqual((result.returncode, result.stderr), (0, ""))
        (self.root / f"{package}.json").write_text(result.stdout, encoding="utf-8")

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
  /orders/{id}:
    get:
      operationId: getOrder
      parameters: [{name: id, in: path, required: true, schema: {type: string}}]
      responses: {"200": {description: One order}}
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
ORDERS_CLIENT = """\
import urllib.request


class OrdersClient:
    def __init__(self, base_url: str) -> None:
        self.base_url = base_url

    def list_orders(self) -> bytes:
        with urllib.request.urlopen(f"{self.base_url}/orders") as response:
            return response.read()

    def get_order(self, order_id: str) -> bytes:
        with urllib.request.urlopen(f"{self.base_url}/orders/{order_id}") as response:
            return response.read()
"""
ORDERS_CLIENT_MAP = {
    "version": "1",
    "clients": [{
        "class": "shop.orders_client.OrdersClient",
        "service": "contracts/orders/v1",
        "methods": {"list_orders": "listOrders", "get_order": "getOrder"},
    }],
}


class ServiceOperationTest(unittest.TestCase):
    """Compare a Go provider and a Python consumer that have separate source trees."""

    @classmethod
    def setUpClass(cls):
        root = Path(cls.enterClassContext(tempfile.TemporaryDirectory()))
        starchart = root / "starchart"
        cls.root, cls.starchart = root, starchart
        subprocess.run(["go", "build", "-o", starchart, "./cmd/starchart"], cwd=ROOT, check=True)
        consumer, provider = root / "consumer", root / "provider"
        cls.consumer, cls.provider = consumer, provider
        (consumer / "shop").mkdir(parents=True)
        (consumer / "shop/__init__.py").write_text("import urllib.request\n", encoding="utf-8")
        (consumer / "shop/orders_client.py").write_text(ORDERS_CLIENT, encoding="utf-8")
        (consumer / "client_map.json").write_text(json.dumps(ORDERS_CLIENT_MAP), encoding="utf-8")
        provider.mkdir()
        (provider / "go.mod").write_text("module example.org/orders\n\ngo 1.27\n", encoding="utf-8")
        (provider / "main.go").write_text('package main\n\nimport "net/http"\n\nfunc main() { _ = http.NewServeMux() }\n',
                                          encoding="utf-8")
        (provider / "openapi.yaml").write_text(CONTRACT, encoding="utf-8")
        cls.report("shop.json", consumer, sys.executable, ROOT / "producers/starchart_python.py",
                   "--package", "shop", "--unit", "shop", "--revision", SHOP)
        cls.report("orders.json", provider, starchart, "inspect", "-report", "orders", "-revision", ORDERS)

    @classmethod
    def report(cls, name, directory, *command, env=None):
        build = {**(os.environ if env is None else env), "GOOS": "linux", "GOARCH": "amd64", "CGO_ENABLED": "0"}
        result = subprocess.run(command, cwd=directory, env=build, capture_output=True, text=True, check=True)
        (cls.root / name).write_text(result.stdout, encoding="utf-8")

    def run_system(self, model, report_name="shop.json", fmt="json", env=None):
        (self.root / "system.yaml").write_text(model, encoding="utf-8")
        result = subprocess.run(
            [self.starchart, "system", "-model", "system.yaml", "-format", fmt,
             "-report", f"shop={report_name}", "-report", "orders=orders.json",
             "-expect", f"shop={SHOP}", "-expect", f"orders={ORDERS}",
             "-contract", "contracts/orders/v1=provider/openapi.yaml"],
            cwd=self.root, env=env, capture_output=True, text=True, check=False,
        )
        self.assertEqual(result.stderr, "")
        return result.returncode, json.loads(result.stdout) if fmt == "json" else result.stdout

    def check(self, model):
        return self.run_system(model)

    def produce_calls(self, app_source, client_map=None, report_name="shop_calls.json", env=None):
        app = self.consumer / "shop/app.py"
        app.write_text(app_source, encoding="utf-8")
        self.addCleanup(app.unlink, missing_ok=True)
        map_path = self.consumer / "client_map.json"
        if client_map is not None:
            map_path = self.consumer / "custom_map.json"
            map_path.write_text(json.dumps(client_map), encoding="utf-8")
            self.addCleanup(map_path.unlink, missing_ok=True)
        self.report(
            report_name, self.consumer, sys.executable, ROOT / "producers/starchart_python.py",
            "--package", "shop", "--unit", "shop", "--revision", SHOP, "--client-map", str(map_path),
            env=env,
        )
        return report_name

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
            ("missing-operation", "missingOp", OPERATIONS_MODEL.replace(required, "operations: [missingOp]}")),
            ("private-operation", "purgeOrders", OPERATIONS_MODEL.replace(required, "operations: [purgeOrders]}")),
            ("missing-permission", "listOrders", OPERATIONS_MODEL.replace(permission, "permissions: []")),
        ):
            with self.subTest(rule):
                status, result = self.check(model)
                self.assertEqual((status, result["gaps"]), (1, []))
                self.assertEqual([(f["rule"], f["requirement"]) for f in result["findings"]],
                                 [(rule, self.requirement(operation, "deny"))])
                self.assertTrue(result["findings"][0]["fix"])

    def test_declared_call(self):
        report = self.produce_calls(
            "from shop.orders_client import OrdersClient\n"
            "def run(client: OrdersClient) -> bytes:\n"
            "    return client.list_orders()\n"
        )
        status, data = self.run_system(OPERATIONS_MODEL, report_name=report, fmt="json")
        self.assertEqual((status, data["findings"], data["gaps"]), (0, [], []))
        want = {**self.requirement("listOrders", "allow"),
                "site": {"path": "shop/app.py", "line": 3, "column": 19}}
        self.assertEqual(data["operations"], [want])
        text_status, text = self.run_system(OPERATIONS_MODEL, report_name=report, fmt="text")
        self.assertEqual(text_status, 0)
        self.assertIn("Observed operations\n", text)
        self.assertIn(f"shop@{SHOP} -> orders@{ORDERS} http contracts/orders/v1@{want['contractRevision']} listOrders shop/app.py:3:19 allow\n", text)

    def test_undeclared_call(self):
        report = self.produce_calls(
            "from shop.orders_client import OrdersClient\n"
            "def run(client: OrdersClient) -> bytes:\n"
            "    return client.get_order('42')\n"
        )
        status, data = self.run_system(OPERATIONS_MODEL, report_name=report, fmt="json")
        self.assertEqual((status, data["gaps"]), (1, []))
        want = {**self.requirement("getOrder", "deny"),
                "site": {"path": "shop/app.py", "line": 3, "column": 19}}
        self.assertEqual(data["operations"], [want])
        self.assertEqual([(f["rule"], f["operation"]) for f in data["findings"]], [("undeclared-operation", want)])
        self.assertTrue(data["findings"][0]["fix"])
        text_status, text = self.run_system(OPERATIONS_MODEL, report_name=report, fmt="text")
        self.assertEqual(text_status, 1)
        self.assertIn(f"shop@{SHOP} -> orders@{ORDERS} http contracts/orders/v1@{want['contractRevision']} getOrder shop/app.py:3:19 deny\n", text)
        self.assertIn(f"undeclared-operation shop -> orders shop/app.py:3:19 contracts/orders/v1@{want['contractRevision']} getOrder:", text)
        self.assertIn("fix: Remove the use, or add getOrder to the service link after the architecture review.\n", text)

    def test_unresolved_and_unused_service(self):
        # Unresolved dynamic call produces unresolved-operation gap in text and JSON.
        report = self.produce_calls(
            "from shop.orders_client import OrdersClient\n"
            "def run(client: OrdersClient, method: str) -> bytes:\n"
            "    return getattr(client, method)()\n"
        )
        status, data = self.run_system(OPERATIONS_MODEL, report_name=report, fmt="json")
        self.assertEqual((status, data["operations"], data["findings"]), (1, [], []))
        self.assertEqual(
            [(g["rule"], g["unit"], g["provider"], g["contract"], g["site"]) for g in data["gaps"]],
            [("unresolved-operation", "shop", "orders", "contracts/orders/v1",
              {"path": "shop/app.py", "line": 3, "column": 12})],
        )
        text_status, text = self.run_system(OPERATIONS_MODEL, report_name=report, fmt="text")
        self.assertEqual(text_status, 1)
        self.assertIn("unresolved-operation shop -> orders shop/app.py:3:12 contracts/orders/v1:", text)
        self.assertIn("fix: Call a mapped method on a receiver with the client type.\n", text)

        # Declared but unused service succeeds with empty operations.
        unused_report = self.produce_calls("from shop.orders_client import OrdersClient\n", report_name="shop_unused.json")
        status, data = self.run_system(OPERATIONS_MODEL, report_name=unused_report, fmt="json")
        self.assertEqual((status, data["operations"], data["findings"], data["gaps"]), (0, [], [], []))

        # Missing service from client map produces unmapped-service gap with repair.
        unmapped_report = self.produce_calls("", client_map={"version": "1", "clients": []}, report_name="shop_unmapped.json")
        status, text = self.run_system(OPERATIONS_MODEL, report_name=unmapped_report, fmt="text")
        self.assertEqual(status, 1)
        self.assertIn("unmapped-service shop -> orders contracts/orders/v1:", text)
        self.assertIn("fix: Add contracts/orders/v1 to the client map.\n", text)

    def test_no_network(self):
        requests_seen = []

        class Handler(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                requests_seen.append(self.path)
                self.send_response(200)
                self.end_headers()

            def log_message(self, format, *args):
                pass

        server = http.server.HTTPServer(("127.0.0.1", 0), Handler)
        self.addCleanup(server.server_close)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        self.addCleanup(server.shutdown)
        port = server.server_address[1]
        offline_env = {
            **os.environ,
            "HTTP_PROXY": "http://127.0.0.1:1",
            "HTTPS_PROXY": "http://127.0.0.1:1",
            "ALL_PROXY": "http://127.0.0.1:1",
            "NO_PROXY": "",
        }
        report = self.produce_calls(
            "from shop.orders_client import OrdersClient\n"
            f"OrdersClient('http://127.0.0.1:{port}').list_orders()\n",
            report_name="shop_offline.json",
            env=offline_env,
        )
        status, data = self.run_system(OPERATIONS_MODEL, report_name=report, fmt="json", env=offline_env)
        self.assertEqual((status, data["findings"], data["gaps"]), (0, [], []))
        self.assertEqual(len(data["operations"]), 1)
        self.assertEqual(requests_seen, [])


if __name__ == "__main__":
    unittest.main()
