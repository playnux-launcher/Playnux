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


def catalog_entry(manifest, archive, readme_name=""):
    kind = manifest.get("kind") or manifest.get("category") or ""
    with open(archive, "rb") as bundle:
        digest = hashlib.sha256(bundle.read()).hexdigest()
    entry = {
        "id": manifest["id"],
        "name": manifest.get("name", manifest["id"]),
        "version": manifest["version"],
        "apiVersion": manifest.get("apiVersion", 3),
        "category": CATEGORIES.get(kind, "misc"),
        "description": manifest.get("description", ""),
        "author": manifest.get("author", "playnux-launcher"),
        "repository": "playnux-launcher/playnux-plugins",
        "downloadUrl": BASE_URL + os.path.basename(archive),
        "sha256": digest,
    }
    if readme_name:
        entry["readmeUrl"] = BASE_URL + readme_name
    return entry


def install_local_package(archive, manifest, plugins_dir, themes_dir):
    """Unpack a local dev package into the isolated profile for first boot."""
    if not plugins_dir or not themes_dir:
        return
    target_root = themes_dir if (manifest.get("kind") or manifest.get("category")) == "theme" else plugins_dir
    target = os.path.join(target_root, manifest["id"])
    shutil.rmtree(target, ignore_errors=True)
    os.makedirs(target, exist_ok=True)
    with zipfile.ZipFile(archive, "r") as bundle:
        for member in bundle.infolist():
            name = member.filename
            normalized = os.path.normpath(name)
            if os.path.isabs(name) or normalized == ".." or normalized.startswith(".." + os.sep):
                raise ValueError(f"unsafe package path: {name}")
            destination = os.path.join(target, normalized)
            if member.is_dir():
                os.makedirs(destination, exist_ok=True)
                continue
            os.makedirs(os.path.dirname(destination), exist_ok=True)
            with bundle.open(member) as source, open(destination, "wb") as output:
                shutil.copyfileobj(source, output)


def main():
    if len(sys.argv) not in (3, 5, 6):
        raise SystemExit("usage: dev-catalog.py <packages-dir> <catalog-dir> [<plugins-dir> <themes-dir> [--install-local]]")
    packages_dir, catalog_dir = sys.argv[1], sys.argv[2]
    plugins_dir, themes_dir = (sys.argv[3], sys.argv[4]) if len(sys.argv) >= 5 and sys.argv[3] != "--install-local" else (None, None)
    install_local = "--install-local" in sys.argv[1:]
    os.makedirs(catalog_dir, exist_ok=True)

    entries = []
    seen_ids = set()
    names = sorted(os.listdir(packages_dir))
    zip_names = [n for n in names if os.path.isfile(os.path.join(packages_dir, n)) and n.endswith(".zip")]
    dir_names = [n for n in names if os.path.isdir(os.path.join(packages_dir, n))]

    for name in zip_names:
        path = os.path.join(packages_dir, name)
        readme_name = ""
        with zipfile.ZipFile(path, "r") as bundle:
            bundle_names = bundle.namelist()
            if "plugin.json" not in bundle_names:
                continue
            manifest = json.loads(bundle.read("plugin.json"))
            if manifest["id"] in seen_ids:
                continue
            if "README.md" in bundle_names:
                readme_name = f"{manifest['id']}.README.md"
                with open(os.path.join(catalog_dir, readme_name), "wb") as out:
                    out.write(bundle.read("README.md"))
        archive = os.path.join(catalog_dir, name)
        shutil.copy2(path, archive)
        # Dev store should let users install from local zips. Pre-install only
        # themes (assets). Go plugins can crash the app when ABI does not match.
        kind = manifest.get("kind") or manifest.get("category")
        if install_local or kind == "theme":
            install_local_package(archive, manifest, plugins_dir, themes_dir)
        seen_ids.add(manifest["id"])
        entries.append(catalog_entry(manifest, archive, readme_name))

    for name in dir_names:
        path = os.path.join(packages_dir, name)
        manifest_path = os.path.join(path, "plugin.json")
        if not os.path.exists(manifest_path):
            continue
        with open(manifest_path) as source:
            manifest = json.load(source)
        if manifest["id"] in seen_ids:
            continue
        archive = os.path.join(catalog_dir, f"{name}-{manifest['version']}.zip")
        with zipfile.ZipFile(archive, "w", zipfile.ZIP_DEFLATED) as bundle:
            for item_path, file_name in package_files(path):
                bundle.write(item_path, file_name)
        kind = manifest.get("kind") or manifest.get("category")
        if install_local or kind == "theme":
            install_local_package(archive, manifest, plugins_dir, themes_dir)
        readme_name = ""
        readme_path = os.path.join(path, "README.md")
        if os.path.isfile(readme_path):
            readme_name = f"{manifest['id']}.README.md"
            shutil.copy2(readme_path, os.path.join(catalog_dir, readme_name))
        seen_ids.add(manifest["id"])
        entries.append(catalog_entry(manifest, archive, readme_name))

    with open(os.path.join(catalog_dir, "registry.json"), "w") as output:
        json.dump({"schemaVersion": 1, "entries": entries}, output, indent=2)
    print(f"catalog: {len(entries)} package(s)")


if __name__ == "__main__":
    main()
