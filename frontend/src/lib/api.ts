import type { ListPage } from "@/lib/list-query"

const tokenCookie = "Admin-Token"

export type Account = {
  id: string
  username: string
  display_name: string
}

type MonitorProbe = { available: boolean; latency_ms: number }

export type MonitorSnapshot = {
  version: string
  go_version: string
  started_at: string
  checked_at: string
  uptime_seconds: number
  status: "HEALTHY" | "DEGRADED"
  memory: {
    heap_allocated_bytes: number
    runtime_bytes: number
    goroutines: number
  }
  postgresql: MonitorProbe & {
    open_connections: number
    in_use: number
    idle: number
    max_open_connections: number
    wait_count: number
    wait_duration_ms: number
  }
  redis: MonitorProbe
}

export type OperationLog = {
  id: string
  request_id: string
  actor_id: string
  actor_username: string | null
  operation_code: string
  target_type: string
  target_id: string | null
  result: "SUCCESS" | "FAILURE"
  error_code: string | null
  duration_ms: number
  created_at: string
}

export type LoginLog = {
  id: string
  request_id: string
  username: string
  user_id: string | null
  ip_address: string | null
  result: "SUCCESS" | "FAILURE" | "RATE_LIMITED"
  reason: string | null
  duration_ms: number
  created_at: string
}

export type MenuOpenMode = "INTERNAL" | "IFRAME" | "NEW_WINDOW"

export type MenuDestination = {
  route_path: string | null
  open_mode: MenuOpenMode
  target_url: string | null
}

export type MenuAccess = {
  menus: ({
    id: string
    parent_id: string | null
    kind: "CATALOG" | "PAGE"
    title: string
    icon?: string | null
    icon_color?: string | null
    permission_code: string | null
  } & MenuDestination)[]
  permissions: string[]
  is_super_admin: boolean
}

export type Credentials = {
  token: string
  token_type: "Bearer"
  expires_at: string
}

export type User = Account & {
  status: "ENABLED" | "DISABLED"
  is_super_admin: boolean
  version: number
  created_at: string
  updated_at: string
}

export type NewUser = Pick<User, "username" | "display_name" | "status"> & {
  password: string
}

export type Role = Pick<
  User,
  "id" | "status" | "version" | "created_at" | "updated_at"
> & {
  code: string
  name: string
}

export type UserRoleSelection = {
  version: number
  roles: (Pick<Role, "id" | "code" | "name" | "status"> & {
    assigned: boolean
  })[]
}

export type MenuOption = {
  id: string
  parent_id: string | null
  title: string
  kind: "CATALOG" | "PAGE" | "BUTTON"
  permission_code: string | null
  enabled: boolean
  assigned: boolean
  grantable: boolean
}

export type RoleMenuSelection = {
  version: number
  menus: MenuOption[]
}

export type MenuRecord = Omit<
  MenuOption,
  "enabled" | "assigned" | "grantable"
> &
  MenuDestination & {
    icon?: string | null
    icon_color?: string | null
    sort_order: number
    status: User["status"]
    version: number
    built_in: boolean
  }

export type MenuChanges = Pick<
  MenuRecord,
  "parent_id" | "title" | "sort_order" | "status" | "icon" | "icon_color"
> &
  Partial<MenuDestination>
export type NewMenu = MenuChanges &
  MenuDestination &
  Pick<MenuRecord, "kind" | "permission_code">

export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export function getToken() {
  return document.cookie
    .split(/;\s*/)
    .find((value) => value.startsWith(`${tokenCookie}=`))
    ?.slice(tokenCookie.length + 1)
}

function writeCookie(value: string, expiresAt: Date) {
  const secure = location.protocol === "https:" ? "; Secure" : ""
  document.cookie = `${tokenCookie}=${value}; Path=/; SameSite=Lax; Expires=${expiresAt.toUTCString()}${secure}`
}

export function saveCredentials(credentials: Credentials) {
  writeCookie(credentials.token, new Date(credentials.expires_at))
}

export function clearCredentials() {
  writeCookie("", new Date(0))
}

type RequestOptions = {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE"
  body?: object
  token?: string
  signal?: AbortSignal
}

async function request<T>(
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

export const api = {
  async monitor(token: string, signal: AbortSignal) {
    return (
      await request<{ data: MonitorSnapshot }>("/system/monitor", {
        token,
        signal,
      })
    ).data
  },
  loginLogs(token: string, params: URLSearchParams, signal: AbortSignal) {
    return request<ListPage<LoginLog>>(`/login-logs?${params}`, {
      token,
      signal,
    })
  },
  async loginLog(token: string, id: string, signal: AbortSignal) {
    return (
      await request<{ data: LoginLog }>(`/login-logs/${id}`, { token, signal })
    ).data
  },
  operationLogs(token: string, params: URLSearchParams, signal: AbortSignal) {
    return request<ListPage<OperationLog>>(`/operation-logs?${params}`, {
      token,
      signal,
    })
  },
  async operationLog(token: string, id: string, signal: AbortSignal) {
    return (
      await request<{ data: OperationLog }>(`/operation-logs/${id}`, {
        token,
        signal,
      })
    ).data
  },
  async menus(token: string, signal: AbortSignal) {
    return (
      await request<{ data: MenuRecord[] }>("/menus/tree", { token, signal })
    ).data
  },
  async menu(token: string, id: string, signal: AbortSignal) {
    return (
      await request<{ data: MenuRecord }>(`/menus/${id}`, { token, signal })
    ).data
  },
  createMenu(token: string, body: NewMenu) {
    return request<{ data: MenuRecord }>("/menus", {
      method: "POST",
      token,
      body,
    })
  },
  updateMenu(
    token: string,
    id: string,
    body: MenuChanges & { version: number }
  ) {
    return request<{ data: MenuRecord }>(`/menus/${id}`, {
      method: "PATCH",
      token,
      body,
    })
  },
  deleteMenu(token: string, id: string, version: number) {
    return request<void>(`/menus/${id}?version=${version}`, {
      method: "DELETE",
      token,
    })
  },
  deleteRole(token: string, id: string, version: number) {
    return request<void>(`/roles/${id}?version=${version}`, {
      method: "DELETE",
      token,
    })
  },
  async updateRole(
    token: string,
    id: string,
    body: Pick<Role, "name" | "status" | "version">
  ) {
    return (
      await request<{ data: Role }>(`/roles/${id}`, {
        method: "PATCH",
        token,
        body,
      })
    ).data
  },
  roles(token: string, params: URLSearchParams, signal: AbortSignal) {
    return request<ListPage<Role>>(`/roles?${params}`, { token, signal })
  },
  async role(token: string, id: string, signal: AbortSignal) {
    return (await request<{ data: Role }>(`/roles/${id}`, { token, signal }))
      .data
  },
  async roleMenus(token: string, id: string, signal: AbortSignal) {
    return (
      await request<{ data: RoleMenuSelection }>(`/roles/${id}/menus`, {
        token,
        signal,
      })
    ).data
  },
  replaceRoleMenus(
    token: string,
    id: string,
    version: number,
    menuIds: string[]
  ) {
    return request<{ data: Role }>(`/roles/${id}/menus`, {
      method: "PUT",
      token,
      body: { version, menu_ids: menuIds },
    })
  },
  async createRole(
    token: string,
    body: Pick<Role, "code" | "name" | "status">
  ) {
    return (
      await request<{ data: Role }>("/roles", { method: "POST", token, body })
    ).data
  },
  deleteUser(token: string, id: string, version: number) {
    return request<void>(`/users/${id}?version=${version}`, {
      method: "DELETE",
      token,
    })
  },
  async updateUser(
    token: string,
    id: string,
    body: Pick<User, "version" | "display_name" | "status">
  ) {
    return (
      await request<{ data: User }>(`/users/${id}`, {
        method: "PATCH",
        token,
        body,
      })
    ).data
  },
  resetUserPassword(
    token: string,
    id: string,
    version: number,
    password: string
  ) {
    return request<void>(`/users/${id}/reset-password`, {
      method: "POST",
      token,
      body: { version, new_password: password },
    })
  },
  async createUser(token: string, body: NewUser) {
    return (
      await request<{ data: User }>("/users", { method: "POST", token, body })
    ).data
  },
  users(token: string, params: URLSearchParams, signal: AbortSignal) {
    return request<ListPage<User>>(`/users?${params}`, { token, signal })
  },
  async user(token: string, id: string, signal: AbortSignal) {
    return (await request<{ data: User }>(`/users/${id}`, { token, signal }))
      .data
  },
  async userRoles(token: string, id: string, signal: AbortSignal) {
    return (
      await request<{ data: UserRoleSelection }>(`/users/${id}/roles`, {
        token,
        signal,
      })
    ).data
  },
  replaceUserRoles(
    token: string,
    id: string,
    version: number,
    roleIds: string[]
  ) {
    return request<{ data: User }>(`/users/${id}/roles`, {
      method: "PUT",
      token,
      body: { version, role_ids: roleIds },
    })
  },
  async setupStatus(signal: AbortSignal) {
    return (
      await request<{ data: { initialized: boolean } }>("/setup/status", {
        signal,
      })
    ).data
  },
  setup(body: Record<string, FormDataEntryValue>) {
    return request("/setup", { method: "POST", body })
  },
  async login(body: Record<string, FormDataEntryValue>) {
    return (
      await request<{ data: Credentials }>("/auth/login", {
        method: "POST",
        body,
      })
    ).data
  },
  async account(token: string, signal?: AbortSignal) {
    return (await request<{ data: Account }>("/me", { token, signal })).data
  },
  async menuAccess(token: string, signal: AbortSignal) {
    return (await request<{ data: MenuAccess }>("/me/menus", { token, signal }))
      .data
  },
  logout(token: string) {
    return request<void>("/auth/logout", { method: "POST", token })
  },
  changePassword(token: string, body: Record<string, FormDataEntryValue>) {
    return request<void>("/me/password", { method: "POST", token, body })
  },
}
