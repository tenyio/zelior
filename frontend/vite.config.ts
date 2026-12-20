import { iconCatalog } from "./scripts/icon-catalog.ts"
import { resolve } from "node:path"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

const port = Number(process.env.ZELIOR_VITE_PORT || 5173)
const developmentOrigin = `http://localhost:${port}`
const backendOrigin = process.env.ZELIOR_API_ORIGIN || "http://localhost:8090"

// Mirror the server's public attachment fallback without proxying Vite's
// modules, static assets, or client-side navigation to the Go API.
const publicAttachment = [
  "^/(?![.@?]|(?:api|health|oauth|open|swagger|src|node_modules|assets|settings)(?:/|[?]|$))",
  "(?!(?:index[.]html|home-extension[.]html|vite[.]svg|favicon[.]ico|robots[.]txt|workspace|attachments|s3-associations|site-menus|theme|icons|users|roles|parameters|dict-types|operation-logs|login-logs|monitor|jobs|open-applications|setup|login|register)/?(?:[?]|$))",
  "(?:[a-zA-Z0-9_-]+/)*[^/?]+(?:[?]|$)",
].join("")

export default defineConfig({
  plugins: [react(), tailwindcss(), iconCatalog()],
  resolve: {
    alias: {
      "@": resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    host: "localhost",
    port,
    strictPort: true,
    proxy: {
      [publicAttachment]: { target: backendOrigin, changeOrigin: true },
      "/api/v1": {
        target: backendOrigin,
        changeOrigin: true,
        configure(proxy) {
          proxy.on("proxyReq", (outgoing, incoming) => {
            if (incoming.headers.origin === developmentOrigin) {
              outgoing.setHeader("Origin", backendOrigin)
            }
          })
        },
      },
    },
  },
})
