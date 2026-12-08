import { defineConfig } from "vite";
import wails from "@wailsio/runtime/plugins/vite";
import { browserPreview } from "./dev/vite-preview.ts";

// https://vitejs.dev/config/
export default defineConfig(({ mode }) => ({
  server: {
    host: "127.0.0.1",
    port: mode === "dev-view" ? 9246 : Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [mode === "dev-view" ? browserPreview() : wails("./bindings")],
}));
