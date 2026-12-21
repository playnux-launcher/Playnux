import { readFile } from "node:fs/promises";
import type { Plugin } from "vite";

const hostBinding = "/bindings/github.com/playnux/ui/host/host.ts";
const snapshot = new URL("../../../.playnux-preview/", import.meta.url);
const builtinThemeID = "theme-playnite-dark";
const artTypes: Record<string, string> = {
  png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg",
  webp: "image/webp", gif: "image/gif", avif: "image/avif",
};
const themeFiles = new Set(["steam-theme"]);
const themeTypes: Record<string, string> = {
  html: "text/html; charset=utf-8", js: "text/javascript; charset=utf-8",
  css: "text/css; charset=utf-8", json: "application/json",
  png: "image/png", jpg: "image/jpeg", jpeg: "image/jpeg", webp: "image/webp",
  svg: "image/svg+xml", gif: "image/gif", avif: "image/avif",
  woff: "font/woff", woff2: "font/woff2",
  ttf: "font/ttf", otf: "font/otf",
};

export function themeAssetSource(id: string, name: string): URL {
  if (id === builtinThemeID) return new URL(`../src/theme/builtin/playnux-dark/${name}`, import.meta.url);
  if (themeFiles.has(id)) return new URL(`../../../../Playnux-Plugins/themes/${id}/${name}`, import.meta.url);
  throw new Error(`unknown preview theme ${id}`);
}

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
      server.middlewares.use("/Inter-Medium.ttf", async (_request, response) => {
        try {
          const font = await readFile(new URL("../public/Inter-Medium.ttf", import.meta.url));
          response.setHeader("Content-Type", "font/ttf");
          response.setHeader("Access-Control-Allow-Origin", "null");
          response.setHeader("Cache-Control", "no-store");
          response.end(font);
        } catch {
          response.statusCode = 404;
          response.end();
        }
      });
      server.middlewares.use("/__playnux-preview/frontend", async (request, response) => {
        const files: Record<string, string> = {
          html: "text/html", css: "text/css", js: "text/javascript", json: "application/json",
          svg: "image/svg+xml", png: "image/png", jpg: "image/jpeg", webp: "image/webp",
        };
        const path = decodeURIComponent((request.url ?? "").split("?")[0]);
        // `/index.html` keeps serving the SDK's example theme; a nested
        // `/<folder>/<file>` serves any other template, so the minimal
        // examples run in the preview without being copied into the app.
        const nested = /^\/([\w-]+)\/([\w][\w./-]*)$/.exec(path);
        const folder = nested ? nested[1] : "example-theme";
        const name = nested ? nested[2] : path.replace(/^\//, "");
        const type = Object.hasOwn(files, name.split(".").pop() ?? "") ? files[name.split(".").pop() ?? ""] : "";
        if (type && !name.split("/").includes("..")) {
          try {
            const file = new URL(`../../../../Playnux-SDK/templates/${folder}/${name}`, import.meta.url);
            const payload = await readFile(file);
            response.setHeader("Content-Type", type);
            response.setHeader("Access-Control-Allow-Origin", "null");
            // The sandbox gives the frame an opaque origin, so 'self' cannot
            // match the shared runtime. The dev server origin takes the place
            // of the `wails:` scheme the Core allows in production.
            const origin = `http://${request.headers.host}`;
            // Mirrors the Core's theme CSP, including inline code: the
            // preview must not be stricter than the app a theme ships into.
            response.setHeader("Content-Security-Policy", `sandbox allow-scripts; default-src 'none'; script-src 'self' 'unsafe-inline' ${origin}; style-src 'self' 'unsafe-inline' ${origin}; img-src 'self' https: data: blob:; font-src 'self' data:; media-src 'self' https: blob:; form-action 'none'; base-uri 'none'`);
            response.end(payload);
            return;
          } catch {
            // The SDK checkout is optional.
          }
        }
        response.statusCode = 404;
        response.end();
      });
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
            response.setHeader("Access-Control-Allow-Origin", "null");
            response.end(image);
            return;
          } catch {
            // This artwork is missing from the local sample.
          }
        }
        response.statusCode = 404;
        response.end();
      });
      // A theme frontend is served from the external plugin checkout with the
      // same /theme-view/<id>/<file> shape the Core uses, so dev-view runs the
      // real package instead of a copy.
      server.middlewares.use("/theme-view", async (request, response) => {
        const match = /^\/([\w-]+)\/([\w][\w./-]*)$/.exec(decodeURIComponent((request.url ?? "").split("?")[0]));
        const id = match?.[1] ?? "";
        const name = match?.[2] ?? "";
        const extension = name.split(".").pop() ?? "";
        const builtin = id === builtinThemeID;
        if (!match || (!builtin && !themeFiles.has(id)) || name.split("/").includes("..") ||
            name === "plugin.json" || (builtin && extension === "html" && name !== "entry.html") ||
            !Object.hasOwn(themeTypes, extension)) {
          response.statusCode = 404;
          response.end();
          return;
        }
        try {
          const file = builtin && name === "theme.js"
            ? new URL("../dist/theme-view/theme-playnite-dark/theme.js", import.meta.url)
            : builtin && name === "Inter-Medium.ttf"
              ? new URL("../public/Inter-Medium.ttf", import.meta.url)
            : themeAssetSource(id, name);
          const payload = await readFile(file);
          response.setHeader("Content-Type", themeTypes[extension]);
          response.setHeader("Cache-Control", "no-store");
          // The sandbox gives the frame an opaque origin, like the Core route.
          // Its module scripts are cross-origin requests from "null".
          response.setHeader("Access-Control-Allow-Origin", "null");
          if (builtin) {
            response.setHeader("X-Content-Type-Options", "nosniff");
            response.setHeader("Content-Security-Policy", `sandbox allow-scripts; default-src 'none'; script-src 'self' 'unsafe-inline' http://${request.headers.host}; style-src 'self' 'unsafe-inline' http://${request.headers.host}; img-src 'self' https: data: blob:; font-src 'self' data:; media-src 'self' http://127.0.0.1:* https: blob:; frame-src http://127.0.0.1:*; form-action 'none'; base-uri 'none'`);
          }
          response.end(payload);
        } catch {
          response.statusCode = 404;
          response.end();
        }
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
