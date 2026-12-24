import { defineConfig } from "vitest/config";

export default defineConfig({
  resolve: { alias: { "@": new URL("./src", import.meta.url).pathname.replace(/^\/([A-Z]:)/, "$1") } },
  test: { include: ["src/**/*.test.ts"] },
});
