#!/usr/bin/env python3
"""Chronos dev setup (no Nix, Windows-first).

Default: install every Go tool at @latest into $(go env GOPATH)/bin
(ensured on PATH by the user shell) and verify `make` is on PATH
(OS package manager only; this script never downloads tool binaries).
`buf` installs via go install like every other Go tool; no protoc needed.

Usage:
    python scripts/setup.py           install tools + verify prerequisites
    python scripts/setup.py generate  run buf/sqlc generation when configured
"""
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

TOOLS = [
    "github.com/bufbuild/buf/cmd/buf",
    "github.com/sqlc-dev/sqlc/cmd/sqlc",
    "github.com/golangci/golangci-lint/v2/cmd/golangci-lint",
    "github.com/goreleaser/goreleaser/v2",
    "mvdan.cc/gofumpt",
    "golang.org/x/tools/cmd/goimports",
    "golang.org/x/tools/cmd/deadcode",
    "golang.org/x/vuln/cmd/govulncheck",
    "golang.org/x/perf/cmd/benchstat",
    "google.golang.org/protobuf/cmd/protoc-gen-go",
    "connectrpc.com/connect/v2/cmd/protoc-gen-connect-go",
]


def run(cmd):
    print("+", " ".join(cmd), flush=True)
    return subprocess.run(cmd, cwd=ROOT).returncode


def generate():
    rc = 0
    if (ROOT / "buf.yaml").exists():
        if (ROOT / "api" / "chronos").exists():
            import shutil as _shutil

            _shutil.rmtree(ROOT / "api" / "chronos")
        rc |= run(["buf", "generate"])
        rc |= run([sys.executable, str(ROOT / "scripts" / "generate_api_docs.py")])
    if (ROOT / "sqlc.yaml").exists():
        rc |= run(["sqlc", "generate"])
    if rc == 0:
        print("generate ok")
    return rc


def main():
    if len(sys.argv) > 1 and sys.argv[1] == "generate":
        return generate()
    failures = []
    if shutil.which("go") is None:
        print("error: go not on PATH (install Go 1.27+)", file=sys.stderr)
        return 1
    for tool in TOOLS:
        if run(["go", "install", f"{tool}@latest"]) != 0:
            failures.append(tool)
    make = shutil.which("make") or (shutil.which("mingw32-make") if sys.platform == "win32" else None)
    if make is None:
        print(
            "error: make not on PATH (Windows: winget install GnuWin32.Make; "
            "Debian/Ubuntu: apt install make; macOS: brew install make)",
            file=sys.stderr,
        )
        failures.append("make")
    else:
        print(f"make: {make}")
    gopath_bin = subprocess.run(
        ["go", "env", "GOPATH"], capture_output=True, text=True
    ).stdout.strip()
    print(f"tools installed into {gopath_bin}/bin (ensure it is on PATH)")
    if failures:
        print(f"FAILED: {', '.join(failures)}", file=sys.stderr)
        return 1
    print("setup ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
