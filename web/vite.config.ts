import path from "path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (id.includes("node_modules/recharts") || id.includes("node_modules/d3-")) {
            return "vendor-charts";
          }
          if (id.includes("node_modules/@tanstack")) {
            return "vendor-tanstack";
          }
          if (id.includes("node_modules/lucide-react") || id.includes("node_modules/cmdk")) {
            return "vendor-ui";
          }
          if (id.includes("node_modules/react") || id.includes("node_modules/react-dom")) {
            return "vendor-react";
          }
        },
      },
    },
  },
  server: {
    port: 5180,
    proxy: {
      "/api": {
        target: process.env.VITE_API_TARGET || "http://localhost:8090",
        changeOrigin: true,
      },
      "/c/": { target: process.env.VITE_API_TARGET || "http://localhost:8090", changeOrigin: true },
      "/sitemap.xml": { target: process.env.VITE_API_TARGET || "http://localhost:8090", changeOrigin: true },
      "/robots.txt": { target: process.env.VITE_API_TARGET || "http://localhost:8090", changeOrigin: true },
    },
  },
});
