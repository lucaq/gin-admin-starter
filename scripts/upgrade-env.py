#!/usr/bin/env python3
"""Upgrade local Compose settings without rotating existing credentials."""
import argparse
import os
import re
import secrets
import shlex
import tempfile
from pathlib import Path

ASSIGNMENT = re.compile(r"^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$")
GENERATED = ("MEMBER_JWT_SECRET", "COMPOSE_REDIS_PASSWORD")
REQUIRED = ("ADMIN_JWT_SECRET", "COMPOSE_MYSQL_PASSWORD", "COMPOSE_MYSQL_ROOT_PASSWORD")

def read_values(text):
    values = {}
    for line in text.splitlines():
        match = ASSIGNMENT.match(line)
        if not match:
            continue
        key, raw = match.groups()
        if key in values:
            raise ValueError(f"Duplicate setting {key}; resolve it manually.")
        try:
            tokens = shlex.split(raw, comments=True, posix=True)
        except ValueError as error:
            raise ValueError(f"Invalid literal setting {key}; resolve it manually.") from error
        # Do not execute or expand configuration; advanced expressions require manual handling.
        if len(tokens) > 1 or (tokens and any(c in tokens[0] for c in ("$", "`", "\n", "\r"))):
            raise ValueError(f"Non-literal setting {key}; resolve it manually.")
        values[key] = tokens[0] if tokens else ""
    return values

def atomic_replace(path, original, updated):
    # Preserve the exact existing bytes; refuse if someone edited in the meantime.
    if path.is_symlink() or path.read_bytes() != original:
        raise ValueError("Configuration changed concurrently; retry after reviewing.")
    fd, tmp = tempfile.mkstemp(prefix=".env.upgrade-", dir=path.parent)
    try:
        with os.fdopen(fd, "wb") as stream:
            stream.write(updated)
        if path.is_symlink() or path.read_bytes() != original:
            raise ValueError("Configuration changed concurrently; retry after reviewing.")
        os.replace(tmp, path)
    finally:
        if os.path.exists(tmp):
            os.unlink(tmp)

def upgrade(root, dry_run=False):
    path = root / ".env"
    if not path.is_file() or path.is_symlink():
        raise ValueError("Root .env missing or linked; run make init for a fresh checkout.")
    original = path.read_bytes()
    text = original.decode("utf-8")
    values = read_values(text)
    missing_required = [key for key in REQUIRED if not values.get(key)]
    if missing_required:
        raise ValueError("Existing credentials missing: " + ", ".join(missing_required) + ". Supply actual values; no database password will be generated or rotated.")
    if values.get("COMPOSE_REDIS_ADDR") not in ("", "redis:6379", None) and not values.get("COMPOSE_REDIS_PASSWORD"):
        raise ValueError("External Redis detected; configure its actual password manually.")
    # Missing keys are appended. Explicit blank keys require manual choice to avoid overriding deliberate values.
    blank = [key for key in GENERATED if key in values and not values[key]]
    if blank:
        raise ValueError("Explicit empty settings require a real value: " + ", ".join(blank))
    missing = [key for key in GENERATED if key not in values]
    if not missing:
        print("Existing Compose credentials are complete; nothing changed.")
        return
    if dry_run:
        print("Would add: " + ", ".join(missing) + " (existing values preserved).")
        return
    added = "\n".join(key + "=" + secrets.token_hex(32) for key in missing)
    suffix = ("" if text.endswith("\n") else "\n") + "\n# Local configuration upgrade (missing keys only)\n" + added + "\n"
    atomic_replace(path, original, original + suffix.encode("utf-8"))
    print("Added: " + ", ".join(missing) + " (existing values preserved).")
    print("Stop/restart the local stack only when intended; Redis now requires the configured password.")

def generate_native(root, dry_run=False):
    target = root / "gin-admin-api" / ".env"
    if target.exists() or target.is_symlink():
        print("Backend .env already exists; nothing changed.")
        return
    source = root / ".env"
    if not source.is_file() or source.is_symlink():
        raise ValueError("Run make init or make upgrade-env first.")
    values = read_values(source.read_text())
    if any(not values.get(key) for key in REQUIRED + GENERATED):
        raise ValueError("Run make upgrade-env first and supply missing credentials.")
    if values.get("COMPOSE_DB_DSN") or values.get("COMPOSE_REDIS_ADDR") not in ("", "redis:6379", None) or values.get("COMPOSE_REDIS_USERNAME") or values.get("COMPOSE_REDIS_DB", "0") not in ("", "0"):
        raise ValueError("Custom/external datastore config detected; create backend .env manually from its example.")
    name = values.get("COMPOSE_MYSQL_DATABASE", "gin_admin")
    username = values.get("COMPOSE_MYSQL_USER", "gin_admin")
    password = values["COMPOSE_MYSQL_PASSWORD"]
    if not re.fullmatch(r"[A-Za-z0-9_-]+", name) or not re.fullmatch(r"[A-Za-z0-9_-]+", username) or not re.fullmatch(r"[A-Za-z0-9_-]+", password):
        raise ValueError("Custom MySQL credentials detected; configure native DB_DSN manually.")
    def port(key, fallback):
        value = values.get(key, fallback)
        if not value.isdecimal() or not 1 <= int(value) <= 65535:
            raise ValueError("Invalid port setting " + key)
        return value
    db_port = port("COMPOSE_MYSQL_PORT", "3306")
    redis_port = port("COMPOSE_REDIS_PORT", "6379")
    api_port = port("COMPOSE_API_PORT", "8080")
    template = (root / "gin-admin-api" / ".env.example").read_text()
    native_keys = read_values(template)
    # Copy shared app/session config, preserving native loopback endpoints.
    replacements = {key: val for key, val in values.items() if key in native_keys and not key.startswith(("COMPOSE_", "DB_DSN", "REDIS_ADDR", "REDIS_PASSWORD", "REDIS_USERNAME", "REDIS_DB", "APP_HTTP_ADDR", "APP_ENV"))}
    replacements.update({
        "APP_HTTP_ADDR": f"127.0.0.1:{api_port}",
        "DB_DSN": f"{username}:{password}@tcp(127.0.0.1:{db_port})/{name}?charset=utf8mb4&parseTime=true&loc=UTC",
        "REDIS_ADDR": f"127.0.0.1:{redis_port}",
        "REDIS_PASSWORD": values["COMPOSE_REDIS_PASSWORD"],
    })
    lines = []
    for line in template.splitlines(keepends=True):
        match = ASSIGNMENT.match(line.rstrip("\r\n"))
        if match and match.group(1) in replacements:
            key = match.group(1)
            line = key + "=" + shlex.quote(replacements[key]) + "\n"
        lines.append(line)
    if dry_run:
        print("Would create native backend .env using existing local Compose values.")
        return
    fd = os.open(target, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "w") as stream:
        stream.write("".join(lines))
    print("Created gin-admin-api/.env using existing local Compose credentials.")

def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--native", action="store_true", help="Create missing native backend .env from existing local credentials.")
    parser.add_argument("--dry-run", action="store_true", help="Print planned keys only; do not edit files.")
    args = parser.parse_args()
    root = Path(__file__).resolve().parents[1]
    try:
        if args.native:
            generate_native(root, args.dry_run)
        else:
            upgrade(root, args.dry_run)
    except (ValueError, OSError) as error:
        parser.exit(1, f"{error}\n")

if __name__ == "__main__":
    main()
