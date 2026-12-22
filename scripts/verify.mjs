import { spawnSync } from "node:child_process"
import { fileURLToPath } from "node:url"

const profile = process.argv[2]
if (!["quick", "standard", "release", "backend", "frontend"].includes(profile) || process.argv.length !== 3) {
  console.error("Usage: node scripts/verify.mjs quick|standard|release|backend|frontend")
  process.exit(2)
}

const root = fileURLToPath(new URL("../", import.meta.url))
const isolated = profile === "release" || profile === "backend"
const env = { ...process.env }
if (isolated) {
  for (const key of ["ZELIOR_TEST_DATABASE_URL", "ZELIOR_TEST_REDIS_ADDR", "ZELIOR_TEST_MINIO_ENDPOINT",
    "ZELIOR_TEST_MINIO_ACCESS_KEY", "ZELIOR_TEST_MINIO_SECRET_KEY", "ZELIOR_TEST_MINIO_BUCKET"]) {
    if (!env[key]?.trim()) {
      console.error("FAIL " + profile + " requires " + key + " for isolated PostgreSQL, Redis and MinIO. See docs/development.md")
      process.exit(1)
    }
  }
} else {
  for (const key of Object.keys(env)) {
    if (key.toUpperCase().startsWith("ZELIOR_TEST_")) delete env[key]
  }
}

function run(command, args, capture = false) {
  const label = [command, ...args].join(" ")
  console.log("RUN ", label)
  // Windows pnpm is a .cmd shim. Only fixed, internal script names enter the shell.
  const shell = process.platform === "win32" && command === "pnpm"
  const result = spawnSync(shell ? label : command, shell ? [] : args, {
    cwd: root, env, encoding: "utf8", maxBuffer: 32 * 1024 * 1024,
    stdio: ["ignore", capture ? "pipe" : "inherit", "inherit"],
    shell,
  })
  if (result.error) throw result.error
  if (result.status !== 0) {
    if (capture) {
      for (const line of result.stdout.trim().split("\n").filter(Boolean)) {
        const event = JSON.parse(line)
        if (event.Output) process.stderr.write(event.Output)
      }
    }
    throw Error(label + " failed")
  }
  if (!capture) console.log("PASS", label)
  return result.stdout
}

function goTests(args, required) {
  const output = run("go", ["test", "-count=1", "-json", ...args], true)
  const passed = new Set()
  const skipped = []
  for (const line of output.trim().split("\n").filter(Boolean)) {
    const { Action, Package, Test } = JSON.parse(line)
    if (!Test) continue
    const id = Package + "." + Test
    if (Action === "pass") passed.add(id)
    if (Action === "skip") skipped.push(id)
  }
  for (const id of skipped) console.log("SKIP", id)
  console.log("Go tests:", passed.size, "passed,", skipped.length, "skipped (including subtests)")
  for (const id of required) {
    if (!passed.has(id)) throw Error("Required test did not pass: " + id)
  }
  if (isolated && skipped.length) throw Error("Skipped tests in " + profile + " profile")
}

const frontend = script => run("pnpm", ["--dir", "frontend", "run", script])
function checkBackend() {
  if (isolated) run("docker", ["version", "--format", "{{.Server.Version}}"])
  if (profile !== "quick") {
    run("go", ["build", "./..."])
    run("go", ["vet", "./..."])
  }
  const required = ["zelior/internal/httpapi.TestSwaggerExcludedFromReleaseBuild"]
  if (isolated) {
    for (const test of ["TestS3Associations", "TestBusinessCacheAcrossInstances", "TestSiteMenus", "TestAttachmentLibrary", "TestSiteSettings", "TestSMSAccounts", "TestSMSAccountPolicies", "TestSMSRecovery", "TestSMSRecoveryEligibility", "TestUploadSettingsMatrix", "TestDefaultPolicyEdits", "TestNotificationSettingsMatrix", "TestSMTPOverride", "TestMigrationUpgrade", "TestEmailActivation", "TestEmailAccounts", "TestVerificationConsumption", "TestAuthenticationFlow", "TestOpenApplicationCascade",
      "TestOpenAuthorizationCodeRedis", "TestParameters", "TestTypedParameters", "TestDictionaries", "TestMonitorAndJobs"]) {
      required.push("zelior/internal/httpapi." + test)
    }
    required.push("zelior/internal/core/cache.TestRedisCacheSharesInvalidation",
      "zelior/internal/core/cache.TestSharedContract", "zelior/internal/core/cache.TestConcurrentContract")
  }
  goTests(["./..."], required)
  if (profile !== "quick") {
    // Only run the tagged contract once. The integration suite needs a fresh database.
    goTests(["-tags=devdocs", "-run", "^TestSwaggerRouteCoverage$", "./internal/httpapi"],
      ["zelior/internal/httpapi.TestSwaggerRouteCoverage"])
  }
}

function checkFrontend() {
  run("node", ["--test", "scripts/reuse-check.test.mjs"])
  frontend("test")
  if (profile === "quick") {
    frontend("typecheck")
  } else {
    frontend("test:typecheck")
    frontend("lint")
    frontend("build")
  }
}

try {
  if (profile !== "frontend") checkBackend()
  if (profile !== "backend") checkFrontend()
  if (profile === "release") run("docker", ["build", "-f", "deploy/Dockerfile", "."])
  console.log("PASS", profile)
  if (profile !== "release") console.log("Release readiness not verified.")
} catch (error) {
  console.error("FAIL", profile, error.message)
  process.exitCode = 1
}
