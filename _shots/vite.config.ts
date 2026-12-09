import { fileURLToPath } from "node:url";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";

export default defineConfig({
  root: fileURLToPath(new URL("..", import.meta.url)),
  plugins: [svelte()],
  clearScreen: false,
  resolve: {
    alias: [
      {
        find: /^(?:\.\.\/lib\/desktop|\.\/lib\/desktop|\.\/desktop)$/,
        replacement: fileURLToPath(new URL("./stubs/core.ts", import.meta.url)),
      },
    ],
  },
  server: { port: 1430, strictPort: true, host: "127.0.0.1" },
});
