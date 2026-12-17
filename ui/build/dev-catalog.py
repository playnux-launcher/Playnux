#!/usr/bin/env python3
"""Build the local catalog used by `make dev`.

Usage: dev-catalog.py <packages-dir> <catalog-dir>

Reads either release `.zip` archives (`make release`) or unpacked `<id>/`
package folders (`plugin.json` + `plugin.so`/assets), copies or zips each
package into `<catalog-dir>`, and writes `registry.json` pointing at the local
HTTP server started by the Makefile.
"""

import hashlib
import json
import os
import shutil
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
    seen_ids = set()
    for name in sorted(os.listdir(packages_dir)):
        path = os.path.join(packages_dir, name)
        if os.path.isfile(path) and name.endswith(".zip"):
            with zipfile.ZipFile(path, "r") as bundle:
                if "plugin.json" not in bundle.namelist():
                    continue
                manifest = json.loads(bundle.read("plugin.json"))
            archive = os.path.join(catalog_dir, name)
            shutil.copy2(path, archive)
            seen_ids.add(manifest["id"])
            entries.append(catalog_entry(packages_dir, manifest, archive))
            continue

        manifest_path = os.path.join(path, "plugin.json")
        if not (os.path.isdir(path) and os.path.exists(manifest_path)):
            continue
        with open(manifest_path) as source:
            manifest = json.load(source)
        if manifest["id"] in seen_ids:
            continue
        archive = os.path.join(catalog_dir, f"{name}-{manifest['version']}.zip")
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as bundle:
            for item_path, file_name in package_files(path):
                bundle.write(item_path, file_name)
        seen_ids.add(manifest["id"])
        entries.append(catalog_entry(path, manifest, archive))

    with open(os.path.join(catalog_dir, "registry.json"), "w") as output:
        json.dump({"schemaVersion": 1, "entries": entries}, output, indent=2)
    print(f"catalog: {len(entries)} package(s)")


if __name__ == "__main__":
    main()
