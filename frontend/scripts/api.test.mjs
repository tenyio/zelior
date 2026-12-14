import assert from "node:assert/strict"
import test from "node:test"
import { api, ApiError } from "../src/lib/api.ts"
import { operationLogDetailHref } from "../src/features/audit/operation-log-location.ts"

test("log detail links preserve a single encoded ID", () => {
  const url = new URL(operationLogDetailHref("42&next=#"), "https://example.test")
  assert.equal(url.pathname, "/operation-logs")
  assert.deepEqual([...url.searchParams], [["detail", "42&next=#"]])
})

test("open platform requests preserve methods, versions, cursors and response envelopes", async t => {
  const calls = []
  const signal = new AbortController().signal
  const app = { id: "7", version: 2, name: "Demo", enabled: true }
  const client = { id: "8", version: 3 }
  const page = { data: [app], total: 1 }
  const results = [page, { data: app }, { data: app }, { data: client }, { data: client },
    { data: { client_secret: "rotated" } }, { data: [] }, null, null]
  t.mock.method(globalThis, "fetch", async (path, options) => {
    assert.equal(options.headers.get("Authorization"), "Bearer token")
    if (options.method === "GET") assert.equal(options.signal, signal)
    if (options.body) assert.equal(options.headers.get("Content-Type"), "application/json")
    calls.push([options.method, path, options.body && JSON.parse(options.body)])
    const result = results.shift()
    return result === null ? new Response(null, { status: 204 }) : Response.json(result)
  })
  assert.deepEqual(await api.openApplications("token", new URLSearchParams({ page: "2" }), signal), page)
  assert.deepEqual(await api.saveOpenApplication("token", app), app)
  assert.deepEqual(await api.saveOpenApplication("token", app, "7"), app)
  assert.deepEqual(await api.saveOpenClient("token", "7", client), client)
  assert.deepEqual(await api.saveOpenClient("token", "7", client, "8"), client)
  assert.deepEqual(await api.rotateOpenSecret("token", "7", client), { client_secret: "rotated" })
  assert.deepEqual(await api.openGrants("token", "8", "a+b&c", signal), [])
  assert.equal(await api.revokeOpenGrant("token", "8", "9"), undefined)
  assert.equal(await api.deleteOpenApplication("token", app), undefined)
  const base = "/api/v1/open-applications"
  assert.deepEqual(calls, [
    ["GET", base + "?page=2", undefined],
    ["POST", base, app],
    ["PUT", base + "/7", app],
    ["POST", base + "/7/clients", client],
    ["PUT", base + "/7/clients/8", client],
    ["POST", base + "/7/clients/8/rotate", { version: 3 }],
    ["GET", base + "/clients/8/grants?after=a%2Bb%26c", undefined],
    ["DELETE", base + "/clients/8/grants/9", undefined],
    ["DELETE", base + "/7?version=2", undefined],
  ])
})

test("version conflicts preserve the API error type", async t => {
  t.mock.method(globalThis, "fetch", async () =>
    Response.json({ error: { code: "VERSION_CONFLICT", message: "版本冲突" } }, { status: 409 }))
  await assert.rejects(api.deleteOpenApplication("token", { id: "7", version: 2 }),
    error => error instanceof ApiError && error.status === 409 &&
      error.code === "VERSION_CONFLICT" && error.message === "版本冲突")
})
