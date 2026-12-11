import { spawn } from "node:child_process"
import { once } from "node:events"
import { createServer } from "node:http"

import { completeLogin, discover, revoke, startLogin } from "./oidc.mjs"

const client = { id: process.env.ZELIOR_DESKTOP_CLIENT_ID }
if (!client.id) throw new Error("请配置 ZELIOR_DESKTOP_CLIENT_ID。")
const metadata = await discover(process.env.ZELIOR_ISSUER)
const host = "127.0.0.1"
const callbackPath = "/oauth/callback"
let transaction
let consumed = false

const server = createServer(async (request, response) => {
  const origin = `http://${host}:${server.address().port}`
  const url = new URL(request.url, origin)
  response.setHeader("Cache-Control", "no-store")
  response.setHeader("Referrer-Policy", "no-referrer")
  response.setHeader("Content-Type", "text/plain; charset=utf-8")
  if (request.method !== "GET" || request.headers.host !== new URL(origin).host || url.pathname !== callbackPath) {
    response.writeHead(404).end("未找到回调。")
    return
  }
  if (consumed || url.searchParams.get("state") !== transaction.state) {
    response.writeHead(400).end("无效或已处理的回调。")
    return
  }
  consumed = true
  try {
    const { tokens, profile } = await completeLogin(metadata, client, transaction, url)
    console.log("登录成功")
    console.log(JSON.stringify(profile, null, 2))
    response.end("桌面示例登录成功。请返回终端查看账号资料，可以关闭此页面。")
    // The CLI demo ends after showing the identity, so it releases its grant.
    await revoke(metadata, client, tokens).catch((error) => console.error(error.message))
  } catch (error) {
    console.error(error.message)
    response.writeHead(400).end("登录未完成。请查看终端，重新运行示例。")
    process.exitCode = 1
  } finally {
    clearTimeout(timeout)
    server.close()
  }
})

server.listen(0, host)
await once(server, "listening")
transaction = startLogin(metadata, client, `http://${host}:${server.address().port}${callbackPath}`)
const timeout = setTimeout(() => {
  console.error("等待回调超时。")
  process.exitCode = 1
  server.close()
}, 10 * 60_000)

console.log("请使用系统浏览器打开以下地址")
console.log(transaction.url.href)
if (!process.argv.includes("--no-open")) {
  const command = process.platform === "win32" ? "rundll32.exe" : process.platform === "darwin" ? "open" : "xdg-open"
  const args = process.platform === "win32" ? ["url.dll,FileProtocolHandler", transaction.url.href] : [transaction.url.href]
  const browser = spawn(command, args, { detached: true, stdio: "ignore" })
  browser.on("error", () => console.error("浏览器未能自动打开，请手动打开上面的地址。"))
  browser.unref()
}
