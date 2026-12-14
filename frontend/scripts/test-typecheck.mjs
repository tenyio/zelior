import assert from "node:assert/strict"
import { spawnSync } from "node:child_process"
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"
import ts from "typescript"

// pnpm supplies the project's tsc on PATH even when the fixture lives outside the repo.
const command = JSON.parse(readFileSync("package.json", "utf8")).scripts.typecheck
const dir = mkdtempSync(join(tmpdir(), "zelior-ts-"))
try {
  mkdirSync(join(dir, "src"))
  copyFileSync("tsconfig.json", join(dir, "tsconfig.json"))
  for (const name of ["tsconfig.app.json", "tsconfig.node.json"]) {
    const { config, error } = ts.readConfigFile(name, ts.sys.readFile)
    assert.equal(error, undefined)
    config.compilerOptions.types = []
    writeFileSync(join(dir, name), JSON.stringify(config))
  }
  for (const file of ["src/App.tsx", "vite.config.ts"]) {
    writeFileSync(join(dir, file), 'export const probe: number = "wrong"\n')
  }
  const result = spawnSync(command, { cwd: dir, shell: true, encoding: "utf8" })
  if (result.error) throw result.error
  const output = result.stdout + result.stderr
  assert.notEqual(result.status, 0, "typecheck missed both invalid assignments")
  assert.match(output, /App\.tsx.*TS2322/, output)
  assert.match(output, /vite\.config\.ts.*TS2322/, output)
} finally {
  rmSync(dir, { recursive: true, force: true })
}
