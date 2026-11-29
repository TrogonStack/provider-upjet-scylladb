"""Refresh and verify the source files embedded in the Crossplane provider."""

import argparse
import hashlib
from pathlib import Path
import re
import subprocess
import tempfile


UPSTREAM = Path(__file__).resolve().parents[1] / "upstream"
MODULE = "terraform-provider-scylladb"
ROOT_FILES = {"main.go", "go.mod", "go.sum", "LICENSE"}


def selected(path):
    return (
        path in ROOT_FILES
        or (path.startswith("internal/") and path.endswith(".go") and not path.endswith("_test.go"))
        or path.startswith("licenses/")
        or (path.startswith("docs/resources/") and path.endswith(".md"))
    )


def checksums(directory):
    entries = []
    for path in sorted(directory.rglob("*")):
        if path.is_symlink():
            raise SystemExit(f"Unexpected symlink in provider snapshot: {path}")
        if path.is_file() and path != directory / "SHA256SUMS":
            digest = hashlib.sha256(path.read_bytes()).hexdigest()
            entries.append(f"{digest}  {path.relative_to(directory).as_posix()}\n")
    return "".join(entries)


def verify(directory=UPSTREAM):
    if not re.fullmatch(r"[a-f0-9]{40}\n", (directory / "REVISION").read_text()):
        raise SystemExit("Expected a full upstream Git commit in upstream/REVISION")
    if (directory / "SHA256SUMS").read_text() != checksums(directory):
        raise SystemExit("Provider snapshot differs from upstream/SHA256SUMS")


def sync(checkout, revision):
    def git(*args):
        return subprocess.check_output(["git", "-C", checkout, *args])

    commit = git("rev-parse", "--verify", "--end-of-options", revision + "^{commit}").decode().strip()
    with tempfile.TemporaryDirectory(dir=UPSTREAM.parent) as workspace:
        snapshot = Path(workspace) / "new"
        for entry in git("ls-tree", "-rz", commit).split(b"\0"):
            if not entry:
                continue
            metadata, raw_path = entry.split(b"\t", 1)
            path = raw_path.decode()
            if selected(path):
                mode, kind, obj = metadata.split()
                if mode != b"100644" or kind != b"blob":
                    raise SystemExit(f"Expected a regular source file: {path}")
                target = snapshot / MODULE / path
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(git("cat-file", "blob", obj.decode()))
        source = snapshot / MODULE
        if not all((source / name).is_file() for name in ROOT_FILES):
            raise SystemExit("Missing provider module, entry point, dependencies or license")
        if (source / "go.mod").read_text().splitlines()[0] != f"module github.com/TrogonStack/{MODULE}":
            raise SystemExit("Unexpected provider module")
        if not any((source / "docs/resources").glob("*.md")):
            raise SystemExit("Missing generated resource documentation")
        (snapshot / "REVISION").write_text(commit + "\n")
        (snapshot / "SHA256SUMS").write_text(checksums(snapshot))
        verify(snapshot)
        backup = Path(workspace) / "previous"
        if UPSTREAM.exists():
            verify()
            UPSTREAM.rename(backup)
        try:
            snapshot.rename(UPSTREAM)
        except OSError:
            if backup.exists() and not UPSTREAM.exists():
                backup.rename(UPSTREAM)
            raise


if __name__ == "__main__":
    commands = argparse.ArgumentParser()
    subcommands = commands.add_subparsers(dest="command", required=True)
    subcommands.add_parser("verify")
    refresh = subcommands.add_parser("sync")
    refresh.add_argument("checkout", type=Path)
    refresh.add_argument("revision")
    arguments = commands.parse_args()
    if arguments.command == "sync":
        sync(arguments.checkout, arguments.revision)
    else:
        verify()
