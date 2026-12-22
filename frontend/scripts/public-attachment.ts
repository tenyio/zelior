// Mirror the server's public attachment fallback without proxying Vite's
// modules, static assets, or client-side navigation to the Go API.
export const publicAttachment = [
  "^/(?![.@?]|(?:api|health|oauth|open|swagger|src|node_modules|assets|settings)(?:/|[?]|$))",
  "(?!(?:index[.]html|home-extension[.]html|vite[.]svg|favicon[.]ico|robots[.]txt|workspace|attachments|s3-associations|site-menus|theme|icons|users|roles|system-settings|parameters|dict-types|operation-logs|login-logs|monitor|jobs|open-applications|setup|login|register)/?(?:[?]|$))",
  "(?:[a-zA-Z0-9_-]+/)*[^/?]+(?:[?]|$)",
].join("")
