import base64
import json
from pathlib import Path
import sys


NAMES = {"username", "password", "old-password", "wrong-password", ".password-next", "tls.key",
         "original-password", "first-password", "second-password", "third-password", "recovery-password"}


def redact(contents, roots, *, include_usernames=True):
    values = set()
    for root in roots:
        if not root.is_dir() or root.is_symlink():
            raise ValueError("Credential directory unavailable")
        for path in root.rglob("*"):
            if path.name == "username" and not include_usernames:
                continue
            if path.name not in NAMES and path.suffix != ".key":
                continue
            if not path.is_file() or path.is_symlink():
                raise ValueError("Credential input unavailable")
            value = path.read_bytes()
            if not value:
                raise ValueError("Credential input is empty")
            values.update((value, base64.b64encode(value)))
            values.add(value.replace(b"'", b"''"))
            try:
                decoded = value.decode()
            except UnicodeDecodeError:
                pass
            else:
                values.update(json.dumps(decoded, ensure_ascii=ascii_only)[1:-1].encode() for ascii_only in (True, False))
            if path.suffix == ".key":
                values.update(line for line in value.splitlines() if line and not line.startswith(b"-----"))
    for value in sorted(values, key=len, reverse=True):
        contents = contents.replace(value, b"[REDACTED]")
    return contents


if __name__ == "__main__":
    try:
        cleaned = redact(sys.stdin.buffer.read(), [Path(root) for root in sys.argv[1:]])
    except (OSError, ValueError):
        raise SystemExit("Cannot safely redact diagnostics") from None
    sys.stdout.buffer.write(cleaned)
