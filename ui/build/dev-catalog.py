#!/usr/bin/env python3
"""Build the local catalog used by `make dev`.

Usage: dev-catalog.py <packages-dir> <catalog-dir>

Every folder in packages-dir is a plugin or theme package: plugin.json plus
plugin.so or the declared frontend assets. The script zips each package and writes a
registry.json that points at the local HTTP server started by the Makefile.
"""

import hashlib
import json
import os
import sys
import zipfile

BASE_URL = "http://127.0.0.1:18923/"
CATEGORIES = {"store": "store", "metadata": "metadata", "theme": "theme"}


def package_files(directory):
    for parent, folders, files in os.walk(directory):
        folders.sort()
        for name in sorted(files):
            path = os.path.join(parent, name)
            if not os.path.islink(path):
                yield path, os.path.relpath(path, directory)


def catalog_entry(directory, manifest, archive):
    kind = manifest.get("kind") or manifest.get("category") or ""
    with open(archive, "rb") as bundle:
        digest = hashlib.sha256(bundle.read()).hexdigest()
    return {
        "id": manifest["id"],
        "name": manifest.get("name", manifest["id"]),
        "version": manifest["version"],
        "apiVersion": manifest.get("apiVersion", 1),
        "category": CATEGORIES.get(kind, "misc"),
        "description": manifest.get("description", ""),
        "author": manifest.get("author", "playnux-launcher"),
        "repository": "playnux-launcher/playnux-plugins",
        "downloadUrl": BASE_URL + os.path.basename(archive),
        "sha256": digest,
    }


def main():
    if len(sys.argv) != 3:
        raise SystemExit("usage: dev-catalog.py <packages-dir> <catalog-dir>")
    packages_dir, catalog_dir = sys.argv[1], sys.argv[2]
    os.makedirs(catalog_dir, exist_ok=True)

    entries = []
    for name in sorted(os.listdir(packages_dir)):
        directory = os.path.join(packages_dir, name)
        manifest_path = os.path.join(directory, "plugin.json")
        if not (os.path.isdir(directory) and os.path.exists(manifest_path)):
            continue
        with open(manifest_path) as source:
            manifest = json.load(source)
        archive = os.path.join(catalog_dir, f"{name}-{manifest['version']}.zip")
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as bundle:
            for path, file_name in package_files(directory):
                bundle.write(path, file_name)
        entries.append(catalog_entry(directory, manifest, archive))

    with open(os.path.join(catalog_dir, "registry.json"), "w") as output:
        json.dump({"schemaVersion": 1, "entries": entries}, output, indent=2)
    print(f"catalog: {len(entries)} package(s)")


if __name__ == "__main__":
    main()
