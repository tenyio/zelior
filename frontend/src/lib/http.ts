export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

type RequestOptions = {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE"
  body?: object
  token?: string
  signal?: AbortSignal
}

export async function request<T>(
  path: string,
  options: RequestOptions = {}
): Promise<T> {
  const { method = "GET", body, token, signal } = options
  const headers = new Headers({ Accept: "application/json" })
  if (token) headers.set("Authorization", `Bearer ${token}`)
  if (body) headers.set("Content-Type", "application/json")

  const response = await fetch(`/api/v1${path}`, {
    method,
    headers,
    signal,
    body: body ? JSON.stringify(body) : undefined,
  })
  if (response.status === 204) return undefined as T
  const payload = await response.json().catch(() => null)
  if (!response.ok) {
    throw new ApiError(
      response.status,
      payload?.error?.code ?? "REQUEST_FAILED",
      payload?.error?.message ?? "请求未完成，请确认后端服务可用。"
    )
  }
  if (payload === null) throw new Error("后端未返回有效的 JSON 响应。")
  return payload as T
}
