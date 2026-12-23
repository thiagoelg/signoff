import solid from "vite-plugin-solid";
import { defineConfig } from "vitest/config";

export default defineConfig({
  plugins: [solid()],
  resolve: { alias: { "~": new URL("./src", import.meta.url).pathname } },
  build: {
    target: ["chrome120", "firefox140", "safari17.4"],
    outDir: "dist",
    emptyOutDir: true,
    assetsInlineLimit: 0,
  },
  test: { environment: "node", include: ["src/**/*.test.ts"] },
});
