#!/usr/bin/env python3
"""校验后端路由和小程序 API 模块均已被接口文档覆盖。"""

from __future__ import annotations

import re
import sys
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
SERVER_ROUTES = ROOT / "internal" / "httpapi" / "server.go"
FRONTEND_API_DIR = ROOT / ".miniapp" / "utils" / "api"
CONTRACT = ROOT / "docs" / "api" / "frontend-backend-contract.md"

ROUTE_RE = re.compile(
    r'route\(http\.Method(Get|Post|Put|Delete|Patch),\s*"([^"]+)"'
)
DOC_ROUTE_RE = re.compile(
    r"^\|\s*(GET|POST|PUT|DELETE|PATCH)\s*\|\s*`([^`]+)`\s*\|",
    re.MULTILINE,
)
REQUEST_RE = re.compile(
    r"request\(\s*['\"](GET|POST|PUT|DELETE|PATCH)['\"]\s*,\s*['\"]([^'\"]+)['\"]"
)
FUNCTION_RE = re.compile(r"function\s+([A-Za-z_][A-Za-z0-9_]*)\s*\(")


def server_routes() -> set[tuple[str, str]]:
    text = SERVER_ROUTES.read_text(encoding="utf-8")
    return {
        (match.group(1).upper(), match.group(2))
        for match in ROUTE_RE.finditer(text)
    }


def documented_routes(text: str) -> set[tuple[str, str]]:
    return {(method, path) for method, path in DOC_ROUTE_RE.findall(text)}


def export_block(text: str) -> str:
    start = text.find("module.exports")
    if start < 0:
        return ""
    opening = text.find("{", start)
    if opening < 0:
        return ""
    depth = 0
    for index in range(opening, len(text)):
        if text[index] == "{":
            depth += 1
        elif text[index] == "}":
            depth -= 1
            if depth == 0:
                return text[opening + 1:index]
    return ""


def frontend_exports() -> dict[str, set[str]]:
    result: dict[str, set[str]] = {}
    for path in sorted(FRONTEND_API_DIR.glob("*.js")):
        if path.name == "core.js":
            continue
        text = path.read_text(encoding="utf-8")
        defined = set(FUNCTION_RE.findall(text))
        exported = {
            name for name in re.findall(r"\b[A-Za-z_][A-Za-z0-9_]*\b", export_block(text))
            if name in defined
        }
        result[path.stem] = exported
    return result


def frontend_request_paths() -> set[tuple[str, str]]:
    calls: set[tuple[str, str]] = set()
    for path in sorted(FRONTEND_API_DIR.glob("*.js")):
        if path.name == "core.js":
            continue
        text = path.read_text(encoding="utf-8")
        for method, raw_path in REQUEST_RE.findall(text):
            value = raw_path.split("?", 1)[0].strip()
            if value.startswith("/api/"):
                calls.add((method.upper(), value))
    return calls


def route_pattern(path: str) -> re.Pattern[str]:
    parts = re.split(r"(:[^/]+|\*)", path)
    pattern = ""
    for part in parts:
        if part.startswith(":"):
            pattern += r"[^/]+"
        elif part == "*":
            pattern += r".*"
        else:
            pattern += re.escape(part)
    return re.compile("^" + pattern + "$")


def request_is_covered(call: tuple[str, str], routes: set[tuple[str, str]]) -> bool:
    method, path = call
    for route_method, route_path in routes:
        if method != route_method:
            continue
        if route_pattern(route_path).match(path):
            return True
        if path.endswith("/") and route_path.startswith(path):
            return True
    return False


def main() -> int:
    text = CONTRACT.read_text(encoding="utf-8")
    routes = server_routes()
    documented = documented_routes(text)
    missing_routes = sorted(routes - documented)

    missing_modules = []
    missing_functions = []
    for module, functions in frontend_exports().items():
        if f"`utils/api/{module}.js`" not in text:
            missing_modules.append(module)
        for name in sorted(functions):
            if f"`{name}`" not in text:
                missing_functions.append(f"{module}.{name}")

    frontend_calls = frontend_request_paths()
    missing_frontend_routes = sorted(
        call for call in frontend_calls if not request_is_covered(call, routes)
    )

    print(f"server_routes={len(routes)}")
    print(f"documented_routes={len(documented & routes)}")
    print(f"frontend_modules={len(frontend_exports())}")
    print(f"frontend_calls={len(frontend_calls)}")

    failed = False
    if missing_routes:
        failed = True
        print("missing_server_routes:")
        for method, path in missing_routes:
            print(f"  {method} {path}")
    if missing_modules:
        failed = True
        print("missing_frontend_modules:")
        for module in missing_modules:
            print(f"  {module}")
    if missing_functions:
        failed = True
        print("missing_frontend_functions:")
        for name in missing_functions:
            print(f"  {name}")
    if missing_frontend_routes:
        failed = True
        print("frontend_calls_without_server_route:")
        for method, path in missing_frontend_routes:
            print(f"  {method} {path}")

    if failed:
        return 1
    print("API documentation coverage OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())
