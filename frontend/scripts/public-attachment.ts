import { accountPagePattern } from "../src/lib/account-page.ts"

// Mirror the server's public attachment fallback without proxying Vite's
// modules, static assets, or client-side navigation to the Go API.
export const publicAttachment = [
  "^/(?![.@?]|(?:api|health|oauth|open|swagger|src|node_modules|assets)(?:/|[?]|$))",
  "(?!(?:index[.]html|home-extension[.]html|vite[.]svg|favicon[.]ico|robots[.]txt|" +
    accountPagePattern +
    "|setup|login|register)/?(?:[?]|$))",
  "(?:[a-zA-Z0-9_-]+/)*[^/?]+(?:[?]|$)",
].join("")
