import { defineConfig } from "vite";
import { cp, mkdir, rm } from "node:fs/promises";
import { resolve } from "node:path";
import { build as buildScript } from "vite";
import wails from "@wailsio/runtime/plugins/vite";
import { browserPreview } from "./dev/vite-preview.ts";

// https://vitejs.dev/config/
export default defineConfig(({ mode }) => ({
  server: {
    host: "127.0.0.1",
    port: mode === "dev-view" ? 9246 : Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [
    mode === "dev-view" ? browserPreview() : wails("./bindings"),
    {
      name: "playnux-builtin-dark-theme",
      async closeBundle() {
        const source = resolve("src/theme/builtin/playnux-dark");
        const target = resolve("dist/theme-view/theme-playnite-dark");
        await rm(target, { recursive: true, force: true });
        await mkdir(target, { recursive: true });
        for (const file of ["plugin.json", "README.md", "entry.html", "theme.css"]) {
          await cp(resolve(source, file), resolve(target, file));
        }
        await cp(resolve(source, "styles"), resolve(target, "styles"), { recursive: true });
        await mkdir(resolve(target, "big-picture"), { recursive: true });
        await cp(resolve(source, "big-picture/big-picture.css"), resolve(target, "big-picture/big-picture.css"));
        await buildScript({ configFile: false, root: resolve("."), publicDir: false, logLevel: "error", build: { emptyOutDir: false, minify: true, rollupOptions: { input: resolve(source, "library-entry.ts"), output: { dir: target, entryFileNames: "theme.js", format: "iife" } } } });
      },
    },
  ],
}));
