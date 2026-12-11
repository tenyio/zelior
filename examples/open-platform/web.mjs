import { once } from "node:events"
import { createServer } from "node:http"

import { completeLogin, discover, randomValue, revoke, startLogin } from "./oidc.mjs"

const client = { id: process.env.ZELIOR_WEB_CLIENT_ID, secret: process.env.ZELIOR_WEB_CLIENT_SECRET }
if (!client.id || !client.secret) throw new Error("请配置 Web 客户端 ID 和密钥。")
const metadata = await discover(process.env.ZELIOR_ISSUER)
const port = Number(process.env.ZELIOR_EXAMPLE_WEB_PORT ?? 5181)
if (!Number.isInteger(port) || port < 1024 || port > 65535) throw new Error("Web 示例端口必须在 1024 到 65535 之间。")
const origin = new URL(`http://127.0.0.1:${port}`)
const redirect = new URL("/auth/callback", origin).href
const flowCookie = "zelior_example_flow"
const sessionCookie = "zelior_example_session"
const transactions = new Map()
const sessions = new Map()
const cookie = (name, value, maxAge) => `${name}=${value}; Path=/; HttpOnly; SameSite=Lax; Max-Age=${maxAge}`
const escapeHTML = (value) => String(value).replace(/[&<>]/g, (part) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" })[part])

function html(response, content, status = 200) {
  response.writeHead(status, { "Content-Type": "text/html; charset=utf-8" })
  response.end(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>Zelior Web 登录示例</title>
    <meta name="viewport" content="width=device-width, initial-scale=1"><main><h1>Zelior Web 登录示例</h1>${content}</main></html>`)
}

async function endSession(id) {
  const session = sessions.get(id)
  sessions.delete(id)
  if (session) await revoke(metadata, client, session.tokens)
}

const server = createServer(async (request, response) => {
  response.setHeader("Cache-Control", "no-store")
  response.setHeader("Referrer-Policy", "same-origin")
  response.setHeader("X-Content-Type-Options", "nosniff")
  response.setHeader("Content-Security-Policy", "default-src 'none'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
  if (request.headers.host !== origin.host) {
    response.writeHead(400).end()
    return
  }
  const url = new URL(request.url, origin)
  const cookies = Object.fromEntries((request.headers.cookie ?? "").split(/; */).map((item) => item.split("=", 2)))
  const id = cookies[sessionCookie]
  try {
    if (request.method === "GET" && url.pathname === "/") {
      const session = sessions.get(id)
      if (session && session.expiresAt > Date.now()) {
        html(response, `<p>当前已登录</p><pre>${escapeHTML(JSON.stringify(session.profile, null, 2))}</pre>
          <form action="/logout" method="post"><button>退出此示例</button></form>`)
      } else {
        html(response, '<p><a href="/login">使用 Zelior 登录</a></p>')
      }
    } else if (request.method === "GET" && url.pathname === "/login") {
      const key = randomValue()
      const transaction = startLogin(metadata, client, redirect)
      transactions.delete(cookies[flowCookie])
      transactions.set(key, transaction)
      response.writeHead(303, { Location: transaction.url.href, "Set-Cookie": cookie(flowCookie, key, 600) }).end()
    } else if (request.method === "GET" && url.pathname === "/auth/callback") {
      const key = cookies[flowCookie]
      const transaction = transactions.get(key)
      transactions.delete(key)
      response.setHeader("Set-Cookie", cookie(flowCookie, "", 0))
      if (!transaction) throw new Error("找不到登录交易，请从首页重新登录。")
      const { tokens, profile } = await completeLogin(metadata, client, transaction, url)
      await endSession(id).catch((error) => console.error(error.message))
      const next = randomValue()
      const lifetime = Math.min(300, tokens.expires_in)
      sessions.set(next, { tokens, profile, expiresAt: Date.now() + lifetime * 1_000 })
      response.writeHead(303, {
        Location: "/", "Set-Cookie": [cookie(flowCookie, "", 0), cookie(sessionCookie, next, lifetime)],
      }).end()
    } else if (request.method === "POST" && url.pathname === "/logout" && request.headers.origin === origin.origin) {
      response.setHeader("Set-Cookie", cookie(sessionCookie, "", 0))
      try {
        await endSession(id)
        response.writeHead(303, { Location: "/" }).end()
      } catch {
        html(response, '<p>已退出本地示例，Zelior 授权撤销未确认。</p><a href="/">返回首页</a>', 503)
      }
    } else {
      response.writeHead(404).end()
    }
  } catch (error) {
    console.error(error.message)
    html(response, '<p>登录未完成，请从首页重试。</p><a href="/">返回首页</a>', 400)
  }
})

setInterval(() => {
  const now = Date.now()
  for (const [id, value] of transactions) if (value.expiresAt <= now) transactions.delete(id)
  for (const [id, value] of sessions) {
    if (value.expiresAt <= now) void endSession(id).catch((error) => console.error(error.message))
  }
}, 30_000).unref()

server.listen(Number(origin.port), origin.hostname)
await once(server, "listening")
console.log(`Web 登录示例已启动：${origin.href}`)
