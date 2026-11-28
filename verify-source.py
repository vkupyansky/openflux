#!/usr/bin/env python3
"""Verify a pinned source manifest and reject files absent from its inventory."""

import argparse
import hashlib
import os
from pathlib import Path, PurePosixPath
import re
import stat


class InventoryError(ValueError):
    """Source inventory is incomplete, modified, or unsafe to copy."""


def digest_file(path):
    digest = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(256 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def verify_source(source, manifest, expected_manifest_sha256):
    source = Path(source)
    manifest = Path(manifest)
    if not re.fullmatch(r"[0-9a-f]{64}", expected_manifest_sha256):
        raise InventoryError("manifest SHA-256 must contain 64 lowercase hex digits")
    if source.is_symlink() or not source.is_dir():
        raise InventoryError("source must be a real directory")
    if manifest.is_symlink() or not manifest.is_file():
        raise InventoryError("manifest must be a regular file")
    if manifest.stat().st_size > 5 * 1024 * 1024:
        raise InventoryError("manifest is too large")
    if digest_file(manifest) != expected_manifest_sha256:
        raise InventoryError("source manifest SHA-256 differs from the release pin")

    expected = {}
    expected_directories = set()
    for line in manifest.read_text(encoding="utf-8").splitlines():
        match = re.fullmatch(r"([0-9a-f]{64})  (.+)", line)
        if match is None:
            raise InventoryError("invalid source manifest entry")
        checksum, name = match.groups()
        path = PurePosixPath(name)
        if path.is_absolute() or str(path) != name or any(part in (".", "..") for part in path.parts):
            raise InventoryError("source manifest contains a noncanonical relative path")
        if name in expected:
            raise InventoryError("source manifest contains a duplicate path")
        expected[name] = checksum
        expected_directories.update(str(parent) for parent in path.parents if str(parent) != ".")
    if not expected:
        raise InventoryError("source manifest is empty")

    actual = set()
    actual_directories = set()
    for directory, directories, files in os.walk(source, followlinks=False):
        for name in directories + files:
            path = Path(directory) / name
            mode = path.lstat().st_mode
            relative = path.relative_to(source).as_posix()
            if stat.S_ISDIR(mode):
                actual_directories.add(relative)
            elif stat.S_ISREG(mode):
                actual.add(relative)
            else:
                raise InventoryError("source contains a symlink or special filesystem entry")
    if actual != set(expected) or actual_directories != expected_directories:
        raise InventoryError("source paths differ from the pinned inventory")
    if any(digest_file(source / name) != checksum for name, checksum in expected.items()):
        raise InventoryError("source content differs from the pinned inventory")
    return len(expected)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path)
    parser.add_argument("manifest", type=Path)
    parser.add_argument("--manifest-sha256", required=True)
    arguments = parser.parse_args()
    try:
        count = verify_source(arguments.source, arguments.manifest, arguments.manifest_sha256)
    except (InventoryError, OSError, UnicodeError) as error:
        parser.exit(1, f"Source verification failed: {error}\n")
    print(f"Verified {count} source files and exact directory inventory.")


if __name__ == "__main__":
    main()
