import { appendFileSync } from "node:fs"
import { fileURLToPath } from "node:url"

// Job-level concurrency serializes only identical checks for one commit.
// Require a real successful test step, never a skipped job or a chain of reuse.
export async function verifiedJob(env, read) {
  const { GITHUB_JOB: name, GITHUB_SHA: sha, GITHUB_REF_NAME: branch } = env
  if (env.GITHUB_RUN_ATTEMPT !== "1" || !["dev", "main"].includes(branch)) return
  const other = branch === "main" ? "dev" : "main"
  const query = new URLSearchParams({ event: "push", branch: other, head_sha: sha, per_page: "1" })
  const { workflow_runs: [run] } = await read("workflows/verify.yml/runs?" + query)
  if (!run || run.head_sha !== sha || run.head_branch !== other || run.event !== "push") return
  const { jobs } = await read("runs/" + run.id + "/jobs")
  return jobs.find(job => job.name === name && job.head_sha === sha &&
    job.conclusion === "success" && job.steps.some(step =>
      step.name === "Run " + name + " checks" && step.conclusion === "success"))
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const env = process.env
  const api = env.GITHUB_API_URL + "/repos/" + env.GITHUB_REPOSITORY + "/actions/"
  const job = await verifiedJob(env, async path => {
    const response = await fetch(api + path, {
      headers: { Authorization: "Bearer " + env.GH_TOKEN },
      signal: AbortSignal.timeout(5000),
    })
    if (!response.ok) throw Error("HTTP " + response.status)
    return response.json()
  }).catch(error => {
    console.warn("Unable to verify previous checks, running locally:", error.message)
  })
  if (job) {
    const message = "Reusing successful " + job.name + " checks for " + env.GITHUB_SHA + ": " + job.html_url
    console.log(message)
    appendFileSync(env.GITHUB_STEP_SUMMARY, message + "\n")
    appendFileSync(env.GITHUB_OUTPUT, "reuse=true\n")
  }
}
