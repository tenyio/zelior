import { test } from "node:test"
import assert from "node:assert/strict"
import { verifiedJob } from "./reuse-check.mjs"

const env = { GITHUB_RUN_ATTEMPT: "1", GITHUB_JOB: "backend", GITHUB_SHA: "abc", GITHUB_REF_NAME: "main" }
const run = { id: 7, head_sha: "abc", head_branch: "dev", event: "push" }
const step = { name: "Run backend checks", conclusion: "success" }
const job = { name: "backend", head_sha: "abc", conclusion: "success", steps: [step] }

function lookup(candidate = run, result = job) {
  return async path => {
    if (path === "runs/7/jobs") return { jobs: [result] }
    assert.equal(path, "workflows/verify.yml/runs?event=push&branch=dev&head_sha=abc&per_page=1")
    return { workflow_runs: candidate ? [candidate] : [] }
  }
}

test("reuse the opposite branch's successful job without waiting for unrelated jobs", async () => {
  assert.equal(await verifiedJob(env, lookup()), job)
  const frontend = { ...job, name: "frontend", steps: [{...step, name: "Run frontend checks"}] }
  assert.equal(await verifiedJob({ ...env, GITHUB_JOB: "frontend" }, lookup(run, frontend)), frontend)
})

test("reruns, missing runs, other commits and unrelated events run local checks", async () => {
  assert.equal(await verifiedJob({ ...env, GITHUB_RUN_ATTEMPT: "2" }, assert.fail), undefined)
  for (const other of [null, {...run, head_sha: "old"}, {...run, head_branch: "main"}, {...run, event: "pull_request"}]) {
    assert.equal(await verifiedJob(env, lookup(other)), undefined)
  }
})

test("do not accept a failed, incomplete, skipped or previously reused check", async () => {
  for (const other of [
    {...job, name: "frontend"}, {...job, head_sha: "old"}, {...job, conclusion: null},
    {...job, conclusion: "failure"}, {...job, steps: []},
    {...job, steps: [{...step, conclusion: "skipped"}]},
    {...job, steps: [{...step, conclusion: "failure"}]},
  ]) {
    assert.equal(await verifiedJob(env, lookup(run, other)), undefined)
  }
})
