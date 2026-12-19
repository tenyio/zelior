import { readdirSync, statSync } from "node:fs"
import { join } from "node:path"

const assets = "dist/assets"
const chunks = readdirSync(assets, { recursive: true }).filter(name => name.endsWith(".js"))
if (!chunks.length) throw new Error("No JavaScript chunks found in dist/assets")

for (const chunk of chunks) {
  const bytes = statSync(join(assets, chunk)).size
  if (bytes > 500_000) {
    console.error(`${chunk}: ${bytes} bytes exceeds the 500 kB JavaScript chunk limit`)
    process.exitCode = 1
  }
}
