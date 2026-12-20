export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

// A failed transport can hide a committed write. Check the current record
// before submitting again. Open platform uses CONFLICT for both duplicate
// names and outdated versions, including on secret rotation.
export function mutationFailure(error: unknown, versioned = true) {
  if (!(error instanceof ApiError)) {
    return { message: "无法确认操作结果，请刷新列表后核对。", stale: true }
  }
  return {
    message: error.message,
    stale:
      error.status >= 500 ||
      error.status === 404 ||
      error.code === "VERSION_CONFLICT" ||
      (versioned && error.code === "CONFLICT"),
  }
}

const accessListeners = new Set<(token: string) => void>()

export function onAccessDenied(token: string, refresh: () => void) {
  function listener(requestToken: string) {
    if (requestToken === token) refresh()
  }
  accessListeners.add(listener)
  return () => {
    accessListeners.delete(listener)
  }
}

type RequestOptions = {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE"
  body?: object | FormData
  token?: string
  signal?: AbortSignal
}

export async function request<T>(
  path: string,
  options: RequestOptions = {}
): Promise<T> {
  const { method = "GET", body, token, signal } = options
  // A component can unmount in the same turn (including StrictMode's
  // setup/cleanup pass). Don't send a read that has already been cancelled.
  if (method === "GET" && signal) {
    await Promise.resolve()
    signal.throwIfAborted()
  }
  const headers = new Headers({ Accept: "application/json" })
  if (token) headers.set("Authorization", `Bearer ${token}`)
  const multipart = body instanceof FormData
  if (body && !multipart) headers.set("Content-Type", "application/json")

  const response = await fetch(`/api/v1${path}`, {
    method,
    headers,
    signal,
    body: multipart ? body : body ? JSON.stringify(body) : undefined,
  })
  if (response.status === 204) return undefined as T
  const payload = await response.json().catch(() => null)
  if (!response.ok) {
    if (
      token &&
      !signal?.aborted &&
      path.split("?", 1)[0] !== "/me/permissions" &&
      response.status === 403 &&
      payload?.error?.code === "FORBIDDEN"
    ) {
      accessListeners.forEach((notify) => notify(token))
    }
    throw new ApiError(
      response.status,
      payload?.error?.code ?? "REQUEST_FAILED",
      payload?.error?.message ?? "请求未完成，请确认后端服务可用。"
    )
  }
  if (payload === null) throw new Error("后端未返回有效的 JSON 响应。")
  return payload as T
}
