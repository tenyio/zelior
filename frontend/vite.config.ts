import { accountPagePattern } from "./src/lib/account-page.ts"
import { publicAttachment } from "./scripts/public-attachment.ts"
import { iconCatalog } from "./scripts/icon-catalog.ts"
import { resolve } from "node:path"
import tailwindcss from "@tailwindcss/vite"
import react from "@vitejs/plugin-react"
import { defineConfig } from "vite"

const port = Number(process.env.ZELIOR_VITE_PORT || 5173)
const developmentOrigin = `http://localhost:${port}`
const backendOrigin = process.env.ZELIOR_API_ORIGIN || "http://localhost:8090"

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
      ["^/" + accountPagePattern + "(?:[?]|$)"]: {
        target: backendOrigin,
        changeOrigin: true,
        bypass(req, res) {
          res?.setHeader("Vary", "Accept")
          const url = new URL(req.url!, developmentOrigin)
          if (
            req.headers.accept?.includes("text/html") &&
            url.searchParams.get("attachment") !== "1"
          )
            return req.url
        },
      },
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
