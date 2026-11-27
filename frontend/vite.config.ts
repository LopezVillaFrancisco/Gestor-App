/// <reference types="vitest/config" />
import { fileURLToPath, URL } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  server: {
    port: 5173,
    // En local la SPA llama a /v1/... y Vite lo reenvía a la API de Go (sin CORS).
    proxy: { "/v1": "http://localhost:8080" },
  },
  build: {
    // El chunk principal trae React, el router, Query, supabase-js y Radix (~280 kB gzip); cada
    // pantalla va en su propio chunk. Más que eso no aporta en una app de un solo usuario.
    chunkSizeWarningLimit: 1000,
  },
  test: {
    environment: "node",
    include: ["src/**/*.test.ts"],
  },
});
