import path from "node:path";
import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

// API_PROXY memungkinkan mengarahkan dev server ke backend lain tanpa mengubah kode.
const apiTarget = process.env.API_PROXY ?? "http://localhost:8080";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@": path.resolve(__dirname, "src") } },
  server: {
    port: 5173,
    proxy: { "/api": apiTarget, "/healthz": apiTarget },
  },
  build: {
    rollupOptions: {
      output: {
        // Pisahkan pustaka inti agar cache browser tetap efektif saat kode aplikasi berubah.
        manualChunks: {
          "react-vendor": ["react", "react-dom", "react-router-dom"],
          "query-vendor": ["@tanstack/react-query"],
          "ui-vendor": ["radix-ui", "lucide-react", "sonner"],
        },
      },
    },
  },
  test: {
    environment: "jsdom",
    isolate: false,
    setupFiles: ["./src/test-setup.ts"],
    globals: false,
    testTimeout: 20_000,
  },
});
