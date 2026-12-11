import { createHash, createPublicKey, randomBytes, verify } from "node:crypto"

export const randomValue = () => randomBytes(32).toString("base64url")

export async function discover(issuer) {
  const trusted = new URL(issuer)
  if (
    trusted.origin !== issuer ||
    (trusted.protocol !== "https:" &&
      (trusted.protocol !== "http:" || !["127.0.0.1", "[::1]", "localhost"].includes(trusted.hostname)))
  ) throw new Error("请配置可信的 HTTPS 或本地回环发行方。")

  const metadata = await json(new URL("/.well-known/openid-configuration", trusted))
  if (metadata.issuer !== issuer) throw new Error("发现文档的发行方不匹配。")
  for (const field of ["authorization_endpoint", "token_endpoint", "userinfo_endpoint", "jwks_uri", "revocation_endpoint"]) {
    if (new URL(metadata[field]).origin !== issuer) throw new Error("发现文档包含外部端点。")
  }
  return metadata
}

export function startLogin(metadata, client, redirect) {
  const verifier = randomValue()
  const state = randomValue()
  const nonce = randomValue()
  const url = new URL(metadata.authorization_endpoint)
  url.search = new URLSearchParams({
    client_id: client.id,
    response_type: "code",
    redirect_uri: redirect,
    scope: "openid profile",
    state,
    nonce,
    code_challenge_method: "S256",
    code_challenge: createHash("sha256").update(verifier).digest("base64url"),
  }).toString()
  return { url, verifier, state, nonce, redirect, expiresAt: Date.now() + 10 * 60_000 }
}

export async function completeLogin(metadata, client, transaction, callback) {
  if (Date.now() >= transaction.expiresAt || callback.searchParams.get("state") !== transaction.state) {
    throw new Error("登录交易已过期或 state 校验失败。")
  }
  const code = callback.searchParams.get("code")
  if (!code || callback.searchParams.has("error")) throw new Error("登录未完成或用户取消了授权。")
  const tokens = await json(metadata.token_endpoint, form(client, {
    grant_type: "authorization_code", code,
    redirect_uri: transaction.redirect, code_verifier: transaction.verifier,
  }))
  const subject = await verifyIDToken(metadata, client.id, transaction.nonce, tokens.id_token)
  const profile = await json(metadata.userinfo_endpoint, {
    headers: { Authorization: `Bearer ${tokens.access_token}` },
  })
  if (profile.sub !== subject) throw new Error("用户资料与 ID Token 不匹配。")
  return { tokens, profile }
}

export async function revoke(metadata, client, tokens) {
  await response(metadata.revocation_endpoint, form(client, {
    token: tokens.refresh_token ?? tokens.access_token,
  }))
}

function form(client, fields) {
  const body = new URLSearchParams(fields)
  const headers = {}
  if (client.secret) {
    const formEncode = (value) => new URLSearchParams({ x: value }).toString().slice(2)
    const credentials = `${formEncode(client.id)}:${formEncode(client.secret)}`
    headers.Authorization = "Basic " + Buffer.from(credentials).toString("base64")
  } else {
    body.set("client_id", client.id)
  }
  return { method: "POST", headers, body }
}

async function response(url, options) {
  const result = await fetch(url, { ...options, redirect: "error", signal: AbortSignal.timeout(10_000) })
  if (!result.ok) throw new Error(`Zelior 请求失败（HTTP ${result.status}）。`)
  return result
}

async function json(url, options) {
  return (await response(url, options)).json()
}

async function verifyIDToken(metadata, clientID, nonce, raw) {
  const [header, payload, signature, extra] = String(raw).split(".")
  if (!signature || extra !== undefined) throw new Error("ID Token 格式错误。")
  const decode = (part) => JSON.parse(Buffer.from(part, "base64url").toString("utf8"))
  const { alg, kid } = decode(header)
  if (alg !== "RS256" || typeof kid !== "string") throw new Error("ID Token 签名算法不匹配。")
  const jwks = await json(metadata.jwks_uri)
  const jwk = jwks.keys.find((key) => key.kid === kid && key.kty === "RSA" && key.alg === "RS256" && key.use === "sig")
  if (!jwk || !verify("RSA-SHA256", Buffer.from(`${header}.${payload}`),
    createPublicKey({ key: jwk, format: "jwk" }), Buffer.from(signature, "base64url"))) {
    throw new Error("ID Token 签名校验失败。")
  }
  const claims = decode(payload)
  const now = Date.now() / 1_000
  const audiences = Array.isArray(claims.aud) ? claims.aud : [claims.aud]
  if (claims.iss !== metadata.issuer || audiences.length !== 1 || audiences[0] !== clientID ||
      !Number.isFinite(claims.exp) || claims.exp <= now || !Number.isFinite(claims.iat) ||
      claims.iat > now + 30 || claims.nonce !== nonce || typeof claims.sub !== "string" || !claims.sub) {
    throw new Error("ID Token 声明校验失败。")
  }
  return claims.sub
}
