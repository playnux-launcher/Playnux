import { readFile, writeFile } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const buildDir = dirname(fileURLToPath(import.meta.url));
const versionPath = resolve(buildDir, "../../VERSION");
const embeddedVersionPath = resolve(buildDir, "../internal/release/version.txt");
const configPath = resolve(buildDir, "config.yml");
const version = (await readFile(versionPath, "utf8")).trim();
const [numericVersion, prerelease = ""] = version.split("-", 2);

if (!/^\d+\.\d+\.\d+$/.test(numericVersion)) {
  throw new Error(`Invalid app version in ${versionPath}: ${version}`);
}

const suffix = prerelease ? `${prerelease.split(".")[0].charAt(0).toUpperCase()}${prerelease.split(".")[0].slice(1)}` : "";
const comments = suffix ? `${suffix} ${numericVersion}` : `Playnux ${numericVersion}`;
const config = await readFile(configPath, "utf8");
if (!/^  comments:.*$/m.test(config) || !/^  version:.*$/m.test(config)) {
  throw new Error(`Could not find Wails version fields in ${configPath}`);
}
const updated = config
  .replace(/^  comments:.*$/m, `  comments: "${comments}"`)
  .replace(/^  version:.*$/m, `  version: "${numericVersion}"`);

if (updated !== config) await writeFile(configPath, updated);
await writeFile(embeddedVersionPath, `${version}\n`);
