# /// script
# requires-python = ">=3.11"
# dependencies = ["grimp==3.21", "jedi==0.20.2", "parso==0.8.8"]
# ///
"""Write a Starchart import report for one Python import package."""

import sys

# A file beside the script, for example json.py in a checkout, must not replace a library module.
if __name__ == "__main__" and not sys.flags.safe_path:
    del sys.path[0]

import argparse
import ast
import importlib.machinery
import importlib.util
import io
import json
import logging
import os
import platform
import re
import stat
import tempfile
import tokenize
import unicodedata
import warnings
from collections import Counter
from collections.abc import Iterator, Sequence
from dataclasses import dataclass
from pathlib import Path

import grimp
from grimp.exceptions import GrimpException


VERSION = "1.2.1"  # x-release-please-version

UNIT = re.compile(r"[a-z][a-z0-9_-]{0,62}")
REVISION = re.compile(r"(?!0+\Z)(?:[0-9a-f]{40}|[0-9a-f]{64})")
SERVICE = re.compile(r"[a-z][a-z0-9_-]{0,62}(?:/[a-z][a-z0-9_-]{0,62})*", re.ASCII)
OPERATION = re.compile(r"\w[\w./:-]{0,127}", re.ASCII)
LINE_BREAK = re.compile(r"\r\n|\n|\r")
CLIENT_MAP_LIMIT = 1 << 20
INVALID_CLIENT_MAP = "invalid client map"
UNREADABLE_CLIENT_MAP = "cannot read the client map"
# The name rules of the version 1 report, which do not depend on the interpreter.
NAME = re.compile(r"[A-Za-z_]\w*", re.ASCII)
NUMBERED = re.compile(r"[0-9]\w*", re.ASCII)
KEYWORDS = frozenset(
    "False None True and as assert async await break class continue def del elif else except finally "
    "for from global if import in is lambda nonlocal not or pass raise return try while with yield".split()
)
SUFFIXES = sorted(importlib.machinery.all_suffixes(), key=len, reverse=True)
EPILOG = """\
The report goes to stdout. Coverage gaps and errors go to stderr.

exit status:
  0  the report is written, with complete or incomplete coverage
  1  the producer cannot find or read a package or client map, or cannot write the report
  2  usage error

The producer reads import statements and, with --client-map, mapped client method uses.
It never runs the packages.
It cannot find dynamic imports, for example importlib.import_module.
It gives no evidence of runtime use or service requests.
"""


class ProducerError(Exception):
    """A failure that prevents a report."""


@dataclass(frozen=True)
class Package:
    """One import package in a source directory."""

    name: str
    source: Path
    revision: str

    @property
    def directory(self) -> Path:
        return self.source.joinpath(*self.name.split("."))


@dataclass(frozen=True)
class SourceFile:
    """One importable file, with its module name and its path below the source directory."""

    module: str
    path: str
    readable: bool

    @property
    def package(self) -> str:
        """The package that relative imports in the file start from."""
        return self.module if Path(self.path).stem == "__init__" else self.module.rpartition(".")[0]

    @property
    def report_source(self) -> str | None:
        """The version 1 source name for the report, or None if the file name is unsupported."""
        if valid_name(self.module):
            return self.module
        if NUMBERED.fullmatch(self.module.rpartition(".")[2]) and valid_name(self.package):
            return self.package
        return None


@dataclass(frozen=True)
class ImportedName:
    """One name of an import statement. The base is None above the top package."""

    line: int
    column: int
    base: str | None
    name: str
    star: bool


def report_message(text: str) -> None:
    """Write one diagnostic with ASCII escapes for unusual characters."""
    print("starchart_python: " + text.encode("unicode_escape").decode("ascii"), file=sys.stderr)


def valid_name(name: str) -> bool:
    return all(NAME.fullmatch(part) and part not in KEYWORDS for part in name.split("."))


def within(name: str, root: str) -> bool:
    return name == root or name.startswith(root + ".")


def package_name(value: str) -> str:
    if not valid_name(value):
        raise argparse.ArgumentTypeError("use an absolute import name with ASCII identifiers")
    return value


def unit_id(value: str) -> str:
    if not UNIT.fullmatch(value):
        raise argparse.ArgumentTypeError("use a unit ID of the system model")
    return value


def revision(value: str) -> str:
    if not REVISION.fullmatch(value):
        raise argparse.ArgumentTypeError("use a full commit ID with 40 or 64 lowercase hexadecimal digits")
    return value


def source_directory(value: str) -> Path:
    path = Path(value)
    if not path.is_dir():
        raise argparse.ArgumentTypeError("use an existing directory")
    return path.resolve()


def provider(value: str) -> tuple[str, str]:
    name, separator, commit = value.partition("=")
    if not separator:
        raise argparse.ArgumentTypeError("use PACKAGE=REV")
    return package_name(name), revision(commit)


def parse_arguments(arguments: Sequence[str] | None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        prog="starchart_python", description=__doc__, epilog=EPILOG, allow_abbrev=False,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    parser.add_argument("--package", required=True, type=package_name, help="root import package of the unit")
    parser.add_argument("--unit", required=True, type=unit_id, help="unit ID in the system model")
    parser.add_argument("--revision", required=True, type=revision, metavar="REV",
                        help="full commit ID of the checkout of the unit")
    parser.add_argument("--source", action="append", type=source_directory, metavar="DIR",
                        help="directory that contains an import package (default: the current directory)")
    parser.add_argument("--provider", action="append", default=[], type=provider, metavar="PACKAGE=REV",
                        help="root import package of a provider and the full commit ID of its checkout")
    parser.add_argument("--client-map", metavar="FILE",
                        help="client map JSON file for version 2 service operation evidence")
    options = parser.parse_args(arguments)
    options.source = list(dict.fromkeys(options.source or [Path.cwd()]))
    roots = [options.package, *(name for name, _ in options.provider)]
    if any(within(name, root) for i, name in enumerate(roots) for j, root in enumerate(roots) if i != j):
        parser.error("the packages of --package and --provider must not overlap")
    return options


def find_package(name: str, commit: str, sources: list[Path]) -> Package:
    """Find the source directory of a package without an import of the package."""
    parts = name.split(".")
    for source in sources:
        for length in range(1, len(parts) + 1):
            path = source.joinpath(*parts[:length])
            if path.is_symlink():
                raise ProducerError(f"{path.relative_to(source).as_posix()} is a symbolic link")
            # The lookup by Grimp runs a parent that is not a namespace package.
            if length < len(parts) and any(
                Path(f"{base}{suffix}").exists() for base in (path, path / "__init__") for suffix in SUFFIXES
            ):
                raise ProducerError(f"each parent of the package {name} must be a namespace package")
    found = [source for source in sources if source.joinpath(*parts, "__init__.py").is_file()]
    if len(found) != 1:
        raise ProducerError(f"exactly one source directory must contain the package {name} with __init__.py")
    return Package(name, found[0], commit)


def add_search_path(packages: list[Package]) -> None:
    """Let Grimp find the packages after each installed module."""
    sys.path.extend(str(source) for source in dict.fromkeys(package.source for package in packages))
    for package in packages:
        try:
            spec = importlib.util.find_spec(package.name)
        except (ImportError, ValueError):
            spec = None
        if spec is None or spec.origin != str(package.directory / "__init__.py"):
            raise ProducerError(f"the Python environment has another copy of the package {package.name}")


def source_file(path: Path) -> SourceFile | None:
    """Describe the file at a path below the source directory, or give None if Python cannot import it."""
    suffix = next((suffix for suffix in SUFFIXES if path.name.endswith(suffix)), None)
    if suffix is None:
        return None
    stem = path.name.removesuffix(suffix)
    # Only a cache file has the interpreter tag, which an import statement cannot name.
    if path.parent.name == "__pycache__" and suffix == ".pyc" and "." in stem:
        return None
    parts = path.parent.parts if stem == "__init__" else (*path.parent.parts, stem)
    # An import statement cannot name a file or directory that contains a dot.
    readable = suffix == ".py" and not any("." in part for part in parts)
    return SourceFile(".".join(parts), path.as_posix(), readable)


def scan_package(package: Package) -> Iterator[SourceFile]:
    """Give each importable file. A symbolic link could lead out of the checkout."""
    def fail(error: OSError) -> None:
        path = Path(error.filename).relative_to(package.source).as_posix()
        raise ProducerError(f"cannot read the directory {path}") from None

    for root, directories, files in os.walk(package.directory, onerror=fail):
        for name in directories + files:
            path = Path(root, name)
            if path.is_symlink():
                raise ProducerError(f"{path.relative_to(package.source).as_posix()} is a symbolic link")
        directories.sort()
        for name in sorted(files):
            file = source_file(Path(root, name).relative_to(package.source))
            if file is not None:
                yield file


def parse_file(package: Package, file: SourceFile) -> ast.Module:
    try:
        with warnings.catch_warnings(action="ignore"):
            return ast.parse(package.source.joinpath(file.path).read_bytes())
    except (OSError, SyntaxError, ValueError, RecursionError, MemoryError):
        raise ProducerError(f"Python {platform.python_version()} cannot read the source file {file.path}") from None


def build_graph(packages: list[Package]) -> grimp.ImportGraph:
    try:
        return grimp.build_graph(
            *(package.name for package in packages), include_external_packages=True, cache_dir=None
        )
    except (GrimpException, OSError, ValueError) as error:
        # The text of the exception can contain source text and absolute paths.
        raise ProducerError(f"Grimp cannot read the packages ({type(error).__name__})") from None


def names_from_module(node: ast.ImportFrom, package: str) -> Iterator[ImportedName]:
    try:
        base = importlib.util.resolve_name("." * node.level + (node.module or ""), package)
    except ImportError:
        base = None
    for alias in node.names:
        star = alias.name == "*"
        name = base if star or base is None else f"{base}.{alias.name}"
        yield ImportedName(node.lineno, node.col_offset + 1, base, name or "", star)


def imported_names(tree: ast.Module, package: str) -> Iterator[ImportedName]:
    """Give the absolute name of each import statement. The base is the module part of the name."""
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                yield ImportedName(node.lineno, node.col_offset + 1, alias.name, alias.name, False)
        elif isinstance(node, ast.ImportFrom):
            yield from names_from_module(node, package)


class Mapper:
    """Maps the Grimp graph of one unit to import evidence."""

    def __init__(self, graph: grimp.ImportGraph, packages: list[Package], files: dict[str, list[SourceFile]]):
        self.graph = graph
        self.packages = packages
        self.scanned: dict[str, SourceFile] = {}
        self.unscanned: list[SourceFile] = []
        self.unscanned_names: set[str] = set()
        for package in packages:
            count = Counter(file.module for file in files[package.name] if file.readable)
            for file in files[package.name]:
                if (file.readable and count[file.module] == 1
                        and file.module in graph.modules and file.report_source is not None):
                    self.scanned[file.module] = file
                    continue
                if package is packages[0]:
                    self.unscanned.append(file)
                # An import statement cannot contain the tags of an extension module.
                parent, _, leaf = file.path.rpartition("/")
                name = f"{parent}/{leaf.partition('.')[0]}".replace("/", ".")
                name = unicodedata.normalize("NFKC", name)  # Python also normalizes the names in statements.
                self.unscanned_names.add(name)
                while (name := name.rpartition(".")[0]) and name not in graph.modules:
                    self.unscanned_names.add(name)

    def targets(self, module: str) -> dict[int, set[str]]:
        """Give the Grimp targets of a module for each line."""
        lines: dict[int, set[str]] = {}
        for target in self.graph.find_modules_directly_imported_by(module):
            for detail in self.graph.get_import_details(importer=module, imported=target):
                lines.setdefault(detail["line_number"], set()).add(target)
        return lines

    def resolve(self, imported: ImportedName, targets: set[str]) -> tuple[str, str] | None:
        """Give the target and its detail, or None for a name that the report cannot contain."""
        if imported.base is None or not valid_name(imported.base):
            return None
        target = max(
            (t for t in targets if within(imported.name, t) and valid_name(t)), key=len, default=None
        )
        if target is None:
            return imported.base, "collapsed"
        exact = (
            (target == imported.name or target == imported.base and imported.name not in self.graph.modules)
            and not self.graph.is_module_squashed(target)
            and imported.name not in self.unscanned_names
            and not (imported.star and self.has_submodules(target))
        )
        return target, "exact" if exact else "collapsed"

    def has_submodules(self, module: str) -> bool:
        return bool(self.graph.find_children(module)) or any(
            name.startswith(module + ".") for name in self.unscanned_names
        )

    def resolution(self, target: str, detail: str) -> dict[str, str]:
        owner = next((package for package in self.packages if within(target, package.name)), None)
        result = {"kind": "python", "package": owner.name if owner else target, "detail": detail}
        if owner and owner is not self.packages[0]:
            result["revision"] = owner.revision
        return result


@dataclass(frozen=True)
class ClientMapping:
    """One client class and its mapped service operations."""

    class_name: str
    service: str
    methods: dict[str, str]


def _no_duplicate_keys(pairs: list[tuple[str, object]]) -> dict[str, object]:
    result: dict[str, object] = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate key")
        result[key] = value
    return result


def _reject_constant(value: str) -> object:
    raise ValueError(f"unsupported constant: {value}")


def _read_regular_file(path_str: str, limit: int) -> bytes:
    path = Path(path_str)
    if ".." in path.parts:
        raise ProducerError(f"{INVALID_CLIENT_MAP}: parent path")
    current = Path(path.anchor) if path.is_absolute() else Path()
    for part in path.parts[1:] if path.is_absolute() else path.parts:
        current = current / part
        if current.is_symlink():
            raise ProducerError(f"{INVALID_CLIENT_MAP}: symbolic link")
    try:
        resolved = path.resolve(strict=True)
    except OSError:
        raise ProducerError(UNREADABLE_CLIENT_MAP) from None
    if resolved != path.absolute():
        raise ProducerError(f"{INVALID_CLIENT_MAP}: symbolic link")
    flags = os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0)
    try:
        fd = os.open(resolved, flags)
    except OSError:
        raise ProducerError(UNREADABLE_CLIENT_MAP) from None
    try:
        info = os.fstat(fd)
        if not stat.S_ISREG(info.st_mode):
            raise ProducerError(f"{INVALID_CLIENT_MAP}: must be a regular file")
        with os.fdopen(fd, "rb") as handle:
            fd = -1
            data = handle.read(limit + 1)
    except OSError:
        raise ProducerError(UNREADABLE_CLIENT_MAP) from None
    finally:
        if fd >= 0:
            os.close(fd)
    if len(data) > limit:
        raise ProducerError(f"{INVALID_CLIENT_MAP}: exceeds size limit")
    return data


def _parse_client_methods(methods: object) -> dict[str, str]:
    if not isinstance(methods, dict) or not methods:
        raise ProducerError(f"{INVALID_CLIENT_MAP}: invalid methods")
    parsed: dict[str, str] = {}
    for method, operation in methods.items():
        if not isinstance(method, str) or not NAME.fullmatch(method) or method in KEYWORDS or not _is_non_special(method):
            raise ProducerError(f"{INVALID_CLIENT_MAP}: invalid method name")
        if not isinstance(operation, str) or not OPERATION.fullmatch(operation):
            raise ProducerError(f"{INVALID_CLIENT_MAP}: invalid operation ID")
        parsed[method] = operation
    return parsed


def _parse_client_entry(entry: object, package: str, seen_classes: set[str]) -> ClientMapping:
    if not isinstance(entry, dict) or set(entry) != {"class", "service", "methods"}:
        raise ProducerError(INVALID_CLIENT_MAP)
    cls_fqn, service, methods = entry["class"], entry["service"], entry["methods"]
    if (not isinstance(cls_fqn, str) or "." not in cls_fqn or not valid_name(cls_fqn)
            or not within(cls_fqn.rpartition(".")[0], package) or cls_fqn in seen_classes):
        raise ProducerError(f"{INVALID_CLIENT_MAP}: invalid class name")
    seen_classes.add(cls_fqn)
    if not isinstance(service, str) or len(service) > 512 or not SERVICE.fullmatch(service):
        raise ProducerError(f"{INVALID_CLIENT_MAP}: invalid service reference")
    return ClientMapping(cls_fqn, service, _parse_client_methods(methods))


def load_client_map(path_str: str, package: str) -> list[ClientMapping]:
    data = _read_regular_file(path_str, CLIENT_MAP_LIMIT)
    try:
        doc = json.loads(
            data.decode("utf-8"),
            object_pairs_hook=_no_duplicate_keys,
            parse_constant=_reject_constant,
        )
    except (ValueError, RecursionError, MemoryError):
        raise ProducerError(INVALID_CLIENT_MAP) from None
    if not isinstance(doc, dict) or set(doc) != {"version", "clients"} or doc["version"] != "1":
        raise ProducerError(INVALID_CLIENT_MAP)
    clients = doc["clients"]
    if not isinstance(clients, list):
        raise ProducerError(INVALID_CLIENT_MAP)
    seen_classes: set[str] = set()
    return [_parse_client_entry(entry, package, seen_classes) for entry in clients]


def _byte_to_char(line: str, byte_col: int) -> int:
    return len(line.encode("utf-8")[:byte_col].decode("utf-8"))


def _char_to_byte(line: str, char_col: int) -> int:
    return len(line[:char_col].encode("utf-8"))


NON_CALLABLE_BUILTINS = frozenset({
    "builtins.bool", "builtins.bytes", "builtins.complex", "builtins.dict",
    "builtins.float", "builtins.frozenset", "builtins.int", "builtins.list",
    "builtins.NoneType", "builtins.set", "builtins.str", "builtins.tuple",
})


def _read_source_text(path: Path, display_path: str) -> str:
    try:
        raw = path.read_bytes()
        encoding, _ = tokenize.detect_encoding(io.BytesIO(raw).readline)
        return raw.decode(encoding)
    except (OSError, LookupError, SyntaxError, UnicodeDecodeError):
        raise ProducerError(f"Python {platform.python_version()} cannot read the source file {display_path}") from None


def _is_non_special(name: str) -> bool:
    return not (name.startswith("__") and name.endswith("__"))


def _def_key(defn: object) -> tuple[Path, int, str] | None:
    module_path = getattr(defn, "module_path", None)
    line = getattr(defn, "line", None)
    name = getattr(defn, "name", None)
    if module_path is None or line is None or name is None:
        return None
    return Path(module_path).resolve(), line, name


class _ClientIndex:
    """Mapped client classes, their mapped methods, and ancestor resolution across all source roots."""

    def __init__(
        self,
        clients: list[ClientMapping],
        packages: list[Package],
        mapper: Mapper,
        trees: dict[str, ast.Module],
        project: object,
        environment: object,
    ) -> None:
        self.project = project
        self.environment = environment
        self.file_sources: dict[str, Path] = {}
        self.all_classes: dict[tuple[Path, int, str], tuple[ast.ClassDef, str, Path]] = {}
        self.client_defs: dict[tuple[Path, int, str], str] = {}
        self.mapped_methods: dict[tuple[Path, int, str], tuple[str, str, tuple[Path, int, str]]] = {}
        self.mapped_method_services: dict[str, set[str]] = {}
        self.client_ranges: dict[str, list[tuple[int, int, tuple[Path, int, str]]]] = {}
        self._ancestor_cache: dict[tuple[Path, int, str], set[tuple[str, tuple[Path, int, str]]]] = {}

        self._index_scanned_classes(packages, mapper, trees)
        for client in clients:
            self._register_client(client, packages[0], mapper, trees)

    def _index_scanned_classes(
        self,
        packages: list[Package],
        mapper: Mapper,
        trees: dict[str, ast.Module],
    ) -> None:
        for file in mapper.scanned.values():
            owner = next((pkg for pkg in packages if within(file.module, pkg.name)), None)
            if owner is None:
                continue
            self.file_sources[file.path] = owner.source
            abs_path = owner.source.joinpath(file.path).resolve()
            for node in ast.walk(trees[file.path]):
                if isinstance(node, ast.ClassDef):
                    self.all_classes[(abs_path, node.lineno, node.name)] = (node, file.path, owner.source)

    def _register_client(
        self,
        client: ClientMapping,
        consumer: Package,
        mapper: Mapper,
        trees: dict[str, ast.Module],
    ) -> None:
        module_name, _, class_name = client.class_name.rpartition(".")
        file = mapper.scanned.get(module_name)
        if file is None:
            raise ProducerError(f"{INVALID_CLIENT_MAP}: cannot find class {client.class_name}")
        classes = [
            node for node in trees[file.path].body
            if isinstance(node, ast.ClassDef) and node.name == class_name
        ]
        if len(classes) != 1:
            raise ProducerError(f"{INVALID_CLIENT_MAP}: cannot find class {client.class_name}")
        cls_node = classes[0]
        abs_path = consumer.source.joinpath(file.path).resolve()
        cls_key = (abs_path, cls_node.lineno, cls_node.name)
        self.client_defs[cls_key] = client.service
        self.client_ranges.setdefault(file.path, []).append(
            (cls_node.lineno, cls_node.end_lineno or cls_node.lineno, cls_key)
        )
        direct_methods = {
            node.name: node
            for node in cls_node.body
            if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)) and _is_non_special(node.name)
        }
        for method, operation in client.methods.items():
            if method not in direct_methods:
                raise ProducerError(f"{INVALID_CLIENT_MAP}: cannot find method {client.class_name}.{method}")
            fn_node = direct_methods[method]
            self.mapped_methods[(abs_path, fn_node.lineno, method)] = (client.service, operation, cls_key)
            self.mapped_method_services.setdefault(method, set()).add(client.service)

    def mapped_ancestors(self, cls_key: tuple[Path, int, str]) -> set[tuple[str, tuple[Path, int, str]]]:
        """Return all (service, mapped_cls_key) pairs for cls_key itself or any scanned ancestor."""
        if cls_key in self._ancestor_cache:
            return self._ancestor_cache[cls_key]
        result: set[tuple[str, tuple[Path, int, str]]] = set()
        self._ancestor_cache[cls_key] = result
        if cls_key in self.client_defs:
            result.add((self.client_defs[cls_key], cls_key))
        info = self.all_classes.get(cls_key)
        if info is None:
            return result
        cls_node, file_path, source_root = info
        if not cls_node.bases:
            return result
        import jedi

        full_path = source_root.joinpath(file_path)
        text = _read_source_text(full_path, file_path)
        lines = LINE_BREAK.split(text)
        script = jedi.Script(code=text, path=str(full_path.resolve()), project=self.project, environment=self.environment)
        for base in cls_node.bases:
            base_line = base.end_lineno or base.lineno
            base_char = _byte_to_char(lines[base_line - 1], base.end_col_offset or base.col_offset)
            for defn in script.infer(base_line, base_char):
                base_key = _def_key(defn)
                if base_key is not None and base_key != cls_key:
                    result.update(self.mapped_ancestors(base_key))
        return result

    def receiver_clients(self, inferred: Sequence[object]) -> set[tuple[str, tuple[Path, int, str]]]:
        found: set[tuple[str, tuple[Path, int, str]]] = set()
        for defn in inferred:
            key = _def_key(defn)
            if key is not None:
                found.update(self.mapped_ancestors(key))
        return found

    def is_subclass_override(self, defn: object) -> bool:
        parent_fn = getattr(defn, "parent", None)
        if not callable(parent_fn):
            return False
        parent = parent_fn()
        parent_key = _def_key(parent)
        if parent_key is None or parent_key in self.client_defs:
            return False
        return bool(self.mapped_ancestors(parent_key))


def _is_getattr_call(node: ast.Call, lines: list[str], script: object) -> bool:
    if len(node.args) < 2:
        return False
    func = node.func
    if isinstance(func, ast.Name) and func.id == "getattr":
        return True
    if not isinstance(func, (ast.Name, ast.Attribute)):
        return False
    func_line = func.end_lineno or func.lineno
    func_char = _byte_to_char(lines[func_line - 1], func.end_col_offset or func.col_offset)
    inferred = script.infer(func_line, func_char)
    return any(getattr(d, "full_name", None) == "builtins.getattr" for d in inferred)


def _is_data_attribute(inferred: Sequence[object]) -> bool:
    return bool(inferred) and all(
        getattr(d, "type", None) == "instance" and getattr(d, "full_name", None) in NON_CALLABLE_BUILTINS
        for d in inferred
    )


def _trace_client_attribute(
    is_called: bool,
    site: tuple[str, int, int],
    attr_pos: tuple[int, int],
    script: object,
    index: _ClientIndex,
    active: list[tuple[str, tuple[Path, int, str]]],
    enclosing: set[tuple[Path, int, str]],
    found: set[tuple[str, int, int, str, str | None]],
) -> None:
    attr_inferred = script.infer(*attr_pos)
    if not is_called and _is_data_attribute(attr_inferred):
        return
    resolved = [index.mapped_methods[k] for d in attr_inferred if (k := _def_key(d)) in index.mapped_methods]
    if len(attr_inferred) == 1 and len(resolved) == 1 and len(active) == 1:
        svc, op, cls_key = resolved[0]
        if cls_key not in enclosing:
            found.add((*site, svc, op))
        return
    defs = script.goto(*attr_pos, follow_imports=True)
    if defs and all(index.is_subclass_override(d) for d in defs):
        return
    for svc, _ in active:
        found.add((*site, svc, None))


def _trace_unknown_attribute(
    attr_name: str,
    site: tuple[str, int, int],
    attr_pos: tuple[int, int],
    script: object,
    index: _ClientIndex,
    enclosing: set[tuple[Path, int, str]],
    found: set[tuple[str, int, int, str, str | None]],
) -> None:
    if attr_name not in index.mapped_method_services:
        return
    defs = script.goto(*attr_pos, follow_imports=True)
    if not defs:
        for svc in index.mapped_method_services[attr_name]:
            found.add((*site, svc, None))
        return
    matched = [index.mapped_methods[k] for d in defs if (k := _def_key(d)) in index.mapped_methods]
    if not matched:
        return
    if len(defs) == 1 and len(matched) == 1:
        svc, op, cls_key = matched[0]
        if cls_key not in enclosing:
            found.add((*site, svc, op))
        return
    for svc, _, cls_key in matched:
        if cls_key not in enclosing:
            found.add((*site, svc, None))


def _trace_attribute(
    node: ast.Attribute,
    is_called: bool,
    file_path: str,
    lines: list[str],
    script: object,
    index: _ClientIndex,
    enclosing: set[tuple[Path, int, str]],
    found: set[tuple[str, int, int, str, str | None]],
) -> None:
    attr_line = node.end_lineno or node.lineno
    line_text = lines[attr_line - 1]
    end_char = _byte_to_char(line_text, node.end_col_offset or 0)
    attr_char = end_char - len(node.attr)
    site = (file_path, attr_line, _char_to_byte(line_text, attr_char) + 1)
    attr_pos = (attr_line, attr_char)

    recv = node.value
    recv_line = recv.end_lineno or recv.lineno
    recv_char = _byte_to_char(lines[recv_line - 1], recv.end_col_offset or recv.col_offset)
    recv_clients = index.receiver_clients(script.infer(recv_line, recv_char))
    if recv_clients:
        active = [(svc, cls_key) for svc, cls_key in recv_clients if cls_key not in enclosing]
        if active:
            _trace_client_attribute(is_called, site, attr_pos, script, index, active, enclosing, found)
        return
    _trace_unknown_attribute(node.attr, site, attr_pos, script, index, enclosing, found)


def _trace_getattr(
    node: ast.Call,
    file_path: str,
    lines: list[str],
    script: object,
    index: _ClientIndex,
    enclosing: set[tuple[Path, int, str]],
    found: set[tuple[str, int, int, str, str | None]],
) -> None:
    arg0 = node.args[0]
    arg_line = arg0.end_lineno or arg0.lineno
    arg_char = _byte_to_char(lines[arg_line - 1], arg0.end_col_offset or arg0.col_offset)
    inferred = script.infer(arg_line, arg_char)
    matched = index.receiver_clients(inferred)
    site = (file_path, node.lineno, node.col_offset + 1)
    if matched:
        for svc, cls_key in matched:
            if cls_key not in enclosing:
                found.add((*site, svc, None))
        return
    arg1 = node.args[1]
    if not inferred and isinstance(arg1, ast.Constant) and isinstance(arg1.value, str):
        for svc in index.mapped_method_services.get(arg1.value, ()):
            found.add((*site, svc, None))


def _trace_file(
    file: SourceFile,
    consumer: Package,
    tree: ast.Module,
    index: _ClientIndex,
) -> set[tuple[str, int, int, str, str | None]]:
    import jedi

    full_path = consumer.source.joinpath(file.path)
    text = _read_source_text(full_path, file.path)
    lines = LINE_BREAK.split(text)
    script = jedi.Script(
        code=text, path=str(full_path.resolve()), project=index.project, environment=index.environment
    )
    called_attrs = {id(node.func) for node in ast.walk(tree) if isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute)}
    ranges = index.client_ranges.get(file.path, [])
    found: set[tuple[str, int, int, str, str | None]] = set()
    for node in ast.walk(tree):
        if not hasattr(node, "lineno"):
            continue
        enclosing = {cls_key for start, end, cls_key in ranges if start <= node.lineno <= end}
        if isinstance(node, ast.Attribute) and isinstance(node.ctx, ast.Load) and _is_non_special(node.attr):
            _trace_attribute(node, id(node) in called_attrs, file.path, lines, script, index, enclosing, found)
        elif isinstance(node, ast.Call) and _is_getattr_call(node, lines, script):
            _trace_getattr(node, file.path, lines, script, index, enclosing, found)
    return found


def trace_operations(
    clients: list[ClientMapping],
    packages: list[Package],
    files: dict[str, list[SourceFile]],
    trees: dict[str, ast.Module],
    mapper: Mapper,
) -> tuple[list[str], list[dict[str, object]]]:
    import jedi
    import jedi.api.environment

    consumer = packages[0]

    class IsolatedEnvironment(jedi.api.environment.SameEnvironment):
        def get_sys_path(self) -> list[str]:
            return []

    source_dirs = [str(source) for source in dict.fromkeys(package.source for package in packages)]
    project = jedi.Project(
        path=str(consumer.source),
        sys_path=source_dirs,
        smart_sys_path=False,
        load_unsafe_extensions=False,
    )
    environment = IsolatedEnvironment()
    services = sorted({client.service for client in clients})
    uses: set[tuple[str, int, int, str, str | None]] = set()
    saved_cache = jedi.settings.cache_directory
    with tempfile.TemporaryDirectory() as cache_dir, warnings.catch_warnings(action="ignore"):
        jedi.settings.cache_directory = cache_dir
        try:
            index = _ClientIndex(clients, packages, mapper, trees, project, environment)
            if not index.mapped_method_services:
                return services, []
            for file in files[consumer.name]:
                if mapper.scanned.get(file.module) != file:
                    continue
                try:
                    uses.update(_trace_file(file, consumer, trees[file.path], index))
                except ProducerError:
                    raise
                except Exception:
                    raise ProducerError(f"Jedi cannot read the source file {file.path}") from None
        finally:
            jedi.settings.cache_directory = saved_cache
    operations: list[dict[str, object]] = []
    for path, line, column, service, operation in sorted(uses, key=lambda x: (x[0], x[1], x[2], x[3], x[4] or "")):
        entry: dict[str, object] = {"service": service, "site": {"path": path, "line": line, "column": column}}
        if operation is not None:
            entry["operation"] = operation
        operations.append(entry)
    return services, operations


def inspect(
    packages: list[Package],
    clients: list[ClientMapping] | None = None,
) -> tuple[list[dict[str, object]], list[tuple[str, str]], list[str] | None, list[dict[str, object]] | None]:
    """Give the imports of the first package, its coverage gaps, and optional service operations."""
    files = {package.name: list(scan_package(package)) for package in packages}
    trees = {
        file.path: parse_file(package, file)
        for package in packages for file in files[package.name] if file.readable
    }
    saved_path = sys.path.copy()
    saved_modules = set(sys.modules)
    try:
        add_search_path(packages)
        graph = build_graph(packages)
    finally:
        sys.path[:] = saved_path
        for name in tuple(sys.modules):
            if name not in saved_modules and any(within(name, p.name) or within(p.name, name) for p in packages):
                del sys.modules[name]
    mapper = Mapper(graph, packages, files)
    gaps = [("unscanned-file", file.path) for file in mapper.unscanned]
    imports = set()
    for file in files[packages[0].name]:
        if mapper.scanned.get(file.module) != file:
            continue
        lines = mapper.targets(file.module)
        for imported in imported_names(trees[file.path], file.package):
            result = mapper.resolve(imported, lines.get(imported.line, set()))
            if result is None:
                gaps.append(("unsupported-import", f"{file.path}:{imported.line}:{imported.column}"))
            else:
                imports.add((file.path, imported.line, imported.column, *result, file.report_source))
    import_list = [
        {"source": source, "target": target, "site": {"path": path, "line": line, "column": column},
         "resolution": mapper.resolution(target, detail)}
        for path, line, column, target, detail, source in sorted(imports)
    ]
    if clients is None:
        return import_list, gaps, None, None
    services, operations = trace_operations(clients, packages, files, trees, mapper)
    return import_list, gaps, services, operations


def create_report(options: argparse.Namespace) -> tuple[dict[str, object], list[tuple[str, str]]]:
    clients: list[ClientMapping] | None = None
    if options.client_map is not None:
        if sys.version_info >= (3, 15):
            raise ProducerError("Python 3.15 or newer is not supported with --client-map")
        clients = load_client_map(options.client_map, options.package)
    packages = [
        find_package(name, commit, options.source)
        for name, commit in [(options.package, options.revision), *options.provider]
    ]
    imports, gaps, services, operations = inspect(packages, clients)
    report: dict[str, object] = {
        "version": "2" if clients is not None else "1",
        "producer": {"name": "starchart-python", "version": VERSION},
        "unit": options.unit,
        "revision": options.revision,
        "scope": {"language": "python", "interpreter": platform.python_version(),
                  "platform": sys.platform, "tests": True},
        "coverage": {"status": "incomplete" if gaps else "complete", "gaps": sorted({gap for gap, _ in gaps})},
        "imports": imports,
    }
    if services is not None and operations is not None:
        report["services"] = services
        report["operations"] = operations
    return report, gaps


def main(arguments: Sequence[str] | None = None) -> int:
    options = parse_arguments(arguments)
    # Grimp writes raw file names and absolute paths to its log.
    logging.disable(logging.CRITICAL)
    try:
        report, gaps = create_report(options)
    except ProducerError as error:
        report_message(str(error))
        return 1
    except OSError:
        report_message("cannot read the source directories")
        return 1
    for gap, location in gaps:
        report_message(f"{gap}: {location}")
    try:
        sys.stdout.write(json.dumps(report, separators=(",", ":")) + "\n")
        sys.stdout.flush()
    except OSError:
        report_message("cannot write the report")
        # Python flushes stdout again at exit, and a second failure changes the exit status.
        os.dup2(os.open(os.devnull, os.O_WRONLY), sys.stdout.fileno())
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
