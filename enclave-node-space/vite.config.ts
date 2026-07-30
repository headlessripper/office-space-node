import path from "path";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// The Enclave Node Space dev server proxies the node's management API
// (default :47826), which serves the entire /api/* control surface.
// Override the target with VITE_NODE_API_URL when your node runs elsewhere.
const API_TARGET = process.env.VITE_NODE_API_URL ?? "http://127.0.0.1:47826";

export default defineConfig(({ mode }) => ({
  // Relative base so the production build loads over file:// inside Electron.
  base: mode === "production" ? "./" : "/",
  plugins: [react()],
  resolve: {
    alias: {
      "@": path.resolve(__dirname, "./src"),
    },
  },
  build: {
    rollupOptions: {
      output: {
        manualChunks: {
          motion: ["framer-motion"],
          vendor: ["react", "react-dom"],
        },
      },
    },
  },
  server: {
    port: 5990,
    proxy: {
      "/api": {
        target: API_TARGET,
        changeOrigin: true,
        // SSE (/api/logs/stream) needs buffering disabled.
        configure: (proxy) => {
          proxy.on("proxyReq", (proxyReq) => {
            proxyReq.setHeader("Accept-Encoding", "identity");
          });
        },
      },
    },
  },
}));
