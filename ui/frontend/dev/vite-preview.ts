import { readFile } from "node:fs/promises";
import type { Plugin } from "vite";

const hostBinding = "/bindings/github.com/playnux/ui/host/host.ts";
const snapshot = new URL("../../../.playnux-preview/", import.meta.url);
const artTypes: Record<string, string> = {
  png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg",
  webp: "image/webp", gif: "image/gif", avif: "image/avif",
};
const themeFiles = new Set(["steam-theme", "playnite-light", "big-picture-cinema"]);

export function browserPreview(): Plugin {
  return {
    name: "playnux-browser-preview",
    apply: "serve",
    enforce: "pre",
    transform(source, id) {
      if (!id.endsWith(hostBinding)) return;
      const methods = Array.from(source.matchAll(/^export function (\w+)\(/gm), ([, name]) => name);
      return [
        'import { call } from "/dev/preview.ts";',
        ...methods.map((name) => `export const ${name} = (...args) => call(${JSON.stringify(name)}, ...args);`),
      ].join("\n");
    },
    configureServer(server) {
      server.middlewares.use("/__playnux-preview/library.json", async (_request, response) => {
        try {
          const sample = await readFile(new URL("library.json", snapshot));
          response.setHeader("Content-Type", "application/json");
          response.setHeader("Cache-Control", "no-store");
          response.end(sample);
        } catch {
          response.statusCode = 404;
          response.end();
        }
      });
      server.middlewares.use("/artwork/playnux-preview", async (request, response) => {
        const match = /^\/([a-zA-Z0-9_-]+\.([a-z]+))$/.exec(request.url ?? "");
        if (match && Object.hasOwn(artTypes, match[2])) {
          try {
            const image = await readFile(new URL(`artwork/${match[1]}`, snapshot));
            response.setHeader("Content-Type", artTypes[match[2]]);
            response.end(image);
            return;
          } catch {
            // This artwork is missing from the local sample.
          }
        }
        response.statusCode = 404;
        response.end();
      });
      server.middlewares.use("/__playnux-preview/theme", async (request, response) => {
        const match = /^\/([\w-]+)\.css$/.exec(request.url ?? "");
        if (match && themeFiles.has(match[1])) {
          try {
            const file = new URL(`../../../../Playnux-Plugins/themes/${match[1]}/theme.css`, import.meta.url);
            const css = await readFile(file, "utf8");
            response.setHeader("Content-Type", "text/css; charset=utf-8");
            response.end(css);
            return;
          } catch {
            // The external plugin checkout is optional.
          }
        }
        response.statusCode = 404;
        response.end();
      });
    },
  };
}
