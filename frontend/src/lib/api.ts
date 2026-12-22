import type { BrandSettings, SiteInfo } from "./brand.ts"
import type { StoredWorkspace } from "../features/workspace/workspace-layout.ts"
import type { AuthTheme, ThemeSettings } from "./themes.ts"
import { openApi } from "../features/open-platform/api.ts"
import { request } from "./http.ts"
import type { ListPage } from "@/lib/list-query"

export { ApiError, mutationFailure } from "./http.ts"
export type { OpenApplication, OpenClient, OpenClientInput, OpenClientKind, OpenGrant } from "../features/open-platform/api.ts"

const tokenCookie = "Admin-Token"

export type Account = {
  avatar?: string
  id: string
  username: string
  display_name: string
  version: number
  bio?: string
  profile_links?: string[]
  profile_link_icons?: string[]
  email_verified?: boolean
  email?: string
  birthday?: string
  phone_number?: string
  phone_verified?: boolean
  location?: string
}

type MonitorProbe = { available: boolean; latency_ms: number }

export type MonitorJobRun = {
  status: "SUCCEEDED" | "FAILED" | "SKIPPED"
  finished_at: string
  duration_ms: number
}

export type CleanupResult = {
  retention_days: number
  last_run_at: string | null
  last_status: MonitorJobRun["status"] | null
  last_deleted: number
}

export type ScheduledJob = CleanupResult & {
  id: string
  code: string
  name: string
  cron: string
  enabled: boolean
  version: number
  next_run_at: string | null
}

export type JobRun = {
  id: string
  job_id: string
  source: "MANUAL" | "SCHEDULED"
  status: MonitorJobRun["status"]
  actor_id: string | null
  actor_username: string | null
  request_id: string | null
  started_at: string
  finished_at: string
  duration_ms: number
  deleted_rows: number
  result_code: string | null
}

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
  audit_cleanup?: (CleanupResult & { name: string })[]
  cache_jobs?: {
    warmup: MonitorJobRun | null
  }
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

export type ParameterType = "STRING" | "INTEGER" | "BOOLEAN" | "JSON"

export type Parameter = {
  id: string
  key: string
  value_type: ParameterType
  value: string
  description: string
  version: number
  created_at: string
  updated_at: string
}

export type BuiltinSetting = {
  key: string
  value: string
  value_type: ParameterType
  description: string
  version: number
}

export type PermissionAccess = {
  revision?: string
  can_access_console: boolean
  ui_settings?: { site?: SiteInfo; brand?: BrandSettings; app_name: string; default_page_size: number; home_enabled?: boolean; theme?: ThemeSettings }
  permissions: string[]
  is_super_admin: boolean
}

export type Credentials = {
  token: string
  token_type: "Bearer"
  expires_at: string
}

export type User = Pick<Account, "id" | "username" | "display_name" | "avatar"> & {
  outside_scope?: boolean
  activation_required: boolean
  status: "ENABLED" | "DISABLED"
  is_super_admin: boolean
  version: number
  created_at: string
  updated_at: string
}

export type UserActivation = { code?: string; expires_at: string; delivery?: "sent" | "failed" }

export type NewUser = Pick<User, "username" | "display_name" | "status"> & { invite_email?: string }

export type DictionaryOption = { value: string; label: string }

export type Role = Pick<
  User,
  "id" | "status" | "version" | "created_at" | "updated_at"
> & {
  code: string
  name: string
  disallow_console: boolean
  outside_scope?: boolean
}

type DictionaryRecordBase = Pick<
  Role,
  "id" | "status" | "version" | "created_at" | "updated_at"
>

export type DictionaryType = DictionaryRecordBase & {
  code: string
  name: string
}

export type DictionaryItem = DictionaryRecordBase & {
  type_id: string
  value: string
  label: string
  sort_order: number
}

export type DictionaryRecord = DictionaryType | DictionaryItem

export type DictionaryPage = ListPage<DictionaryRecord> & {
  dictionary?: Pick<DictionaryType, "id" | "name">
}

type DictionaryInput =
  | (Pick<DictionaryType, "name" | "status"> & { code: string })
  | (Pick<DictionaryItem, "label" | "sort_order" | "status"> & {
      value: string
    })

type DictionaryChanges =
  | Pick<DictionaryType, "name" | "status" | "version">
  | Pick<DictionaryItem, "label" | "sort_order" | "status" | "version">

export type UserRoleSelection = {
  outside_scope?: boolean
  version: number
  roles: (Pick<Role, "id" | "code" | "name" | "status"> & {
    assigned: boolean
    grantable: boolean
  })[]
}

export type PermissionOption = {
 code:string
 module:string
 title:string
 page:boolean
 assigned:boolean
 grantable:boolean
 super_admin_only?:boolean
}

export type RolePermissionSelection = {
 outside_scope?: boolean
 disallow_console: boolean
 version: number
 permissions: PermissionOption[]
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

function dictionaryPath(parentID?: string, id?: string) {
  const collection = parentID ? `/dict-types/${parentID}/items` : "/dict-types"
  return id ? `${collection}/${id}` : collection
}

export type SMSOptions = { recovery: boolean; login: boolean; registration: boolean; length: number; international: boolean }
export type EmailOptions = { sms: SMSOptions; available: boolean; registration: boolean; domains: DictionaryOption[] }

export type BatchResource = "users" | "roles" | "dict-types" | "jobs" | "parameters" | "open-applications" | { dictionary: string }
export type BatchOperation = "ENABLED" | "DISABLED" | "DELETE"
export type BatchRecord = { id: string; version: number; status?: string; enabled?: boolean }

type ThemeConfig<T> = { value: T; version: number }
type ThemeScope = "home" | "console" | "brand" | "site"

export const api = {
  async themeConfig<T>(token: string, scope: ThemeScope, signal: AbortSignal) {
    return (await request<{ data: ThemeConfig<T | null> }>(`/settings/themes/${scope}`, { token, signal })).data
  },
  async saveThemeConfig<T extends object>(token: string, scope: ThemeScope, body: ThemeConfig<T>) {
    return (await request<{ data: ThemeConfig<T> }>(`/settings/themes/${scope}`, { token, method: "PUT", body })).data
  },
  async setHomeEnabled(token: string, body: { version: number; enabled: boolean }) {
    return (await request<{ data: ThemeConfig<object> }>("/settings/themes/home", { token, method: "PATCH", body })).data
  },
  batch(token: string, resource: BatchResource, operation: BatchOperation, rows: BatchRecord[]) {
    const path = typeof resource === "string" ? "/" + resource : dictionaryPath(resource.dictionary)
    const items = rows.map(({ id, version }) => ({ id, version }))
    const deleting = operation === "DELETE"
    return request<void>(path + (deleting ? "/batch-delete" : "/batch-status"), {
      method: "POST", token,
      body: deleting ? { items } : { items, status: operation },
    })
  },
  async emailOptions(signal: AbortSignal) {
    return (await request<{ data: EmailOptions }>("/auth/email-options", { signal })).data
  },
  async sendSMSCode(phone: string, purpose: "login" | "register" | "recover") {
    return (await request<{ data: { interval: number } }>("/auth/sms-code", { method: "POST", body: { phone, purpose } })).data
  },
  recoverPhone(body: Record<string, FormDataEntryValue>) {
    return request<void>("/auth/sms-recover", { method: "POST", body })
  },
  registerPhone(body: Record<string, FormDataEntryValue>) {
    return request<void>("/auth/sms-register", { method: "POST", body })
  },
  async sendEmailCode(email: string, purpose: "register" | "recover" | "bind" | "change-password", token?: string) {
    const bind = purpose === "bind"
    return (await request<{ data: { interval: number } }>(bind || purpose === "change-password" ? "/me/email-code" : "/auth/email-code", {
      method: "POST", token, body: bind ? { email } : { email, purpose },
    })).data
  },
  submitEmail(kind: "register" | "recover", body: Record<string, FormDataEntryValue>) {
    return request<void>(`/auth/${kind}`, { method: "POST", body })
  },
  ...openApi,
  async dictionaryOptions(token: string, code: string, signal?: AbortSignal) {
    return (await request<{ data: DictionaryOption[] }>(`/dicts/${encodeURIComponent(code)}`, { token, signal })).data
  },
  async jobs(token: string, signal: AbortSignal) {
    return (await request<{ data: ScheduledJob[] }>("/jobs", { token, signal })).data
  },
  async runJob(token: string, id: string) {
    return (await request<{ data: JobRun }>(`/jobs/${id}/run`, {
      token,
      method: "POST",
    })).data
  },
  jobRuns(token: string, id: string, params: URLSearchParams, signal: AbortSignal) {
    return request<ListPage<JobRun>>(`/jobs/${id}/runs?${params}`, { token, signal })
  },
  async updateJob(
    token: string,
    id: string,
    payload: Pick<ScheduledJob, "cron" | "enabled" | "version">,
  ) {
    return request<{ data: ScheduledJob }>(`/jobs/${id}`, {
      token,
      method: "PATCH",
      body: payload,
    })
  },
  dictionaries(
    token: string,
    parentID: string | undefined,
    params: URLSearchParams,
    signal: AbortSignal
  ) {
    return request<DictionaryPage>(
      `${dictionaryPath(parentID)}?${params}`,
      { token, signal }
    )
  },
  async dictionary(
    token: string,
    parentID: string | undefined,
    id: string,
    signal: AbortSignal
  ) {
    return (
      await request<{ data: DictionaryRecord }>(dictionaryPath(parentID, id), {
        token,
        signal,
      })
    ).data
  },
  createDictionary(
    token: string,
    parentID: string | undefined,
    body: DictionaryInput
  ) {
    return request<{ data: DictionaryRecord }>(dictionaryPath(parentID), {
      method: "POST",
      token,
      body,
    })
  },
  updateDictionary(
    token: string,
    parentID: string | undefined,
    id: string,
    body: DictionaryChanges
  ) {
    return request<{ data: DictionaryRecord }>(dictionaryPath(parentID, id), {
      method: "PATCH",
      token,
      body,
    })
  },
  deleteDictionary(
    token: string,
    parentID: string | undefined,
    id: string,
    version: number
  ) {
    return request<void>(`${dictionaryPath(parentID, id)}?version=${version}`, {
      method: "DELETE",
      token,
    })
  },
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
  settingsParameters(token: string, signal: AbortSignal) {
    return request<{ data: BuiltinSetting[] }>("/settings/parameters", { token, signal })
  },
  saveSettingsParameters(token: string, changes: Pick<Parameter, "key" | "version" | "value">[]) {
    return request<{ data: BuiltinSetting[] }>("/settings/parameters", {
      method: "PUT",
      token,
      body: { changes },
    })
  },
  parameters(token: string, params: URLSearchParams, signal: AbortSignal) {
    return request<ListPage<Parameter>>(`/parameters?${params}`, {
      token,
      signal,
    })
  },
  async parameter(token: string, id: string, signal: AbortSignal) {
    return (
      await request<{ data: Parameter }>(`/parameters/${id}`, { token, signal })
    ).data
  },
  createParameter(
    token: string,
    body: Pick<Parameter, "key" | "value_type" | "value" | "description">
  ) {
    return request<{ data: Parameter }>("/parameters", {
      method: "POST",
      token,
      body,
    })
  },
  updateParameter(
    token: string,
    id: string,
    body: Pick<Parameter, "value" | "description" | "version">
  ) {
    return request<{ data: Parameter }>(`/parameters/${id}`, {
      method: "PATCH",
      token,
      body,
    })
  },
  deleteParameter(token: string, id: string, version: number) {
    return request<void>(`/parameters/${id}?version=${version}`, {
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
  async rolePermissions(token: string, id: string, signal: AbortSignal) {
    return (
      await request<{ data: RolePermissionSelection }>(`/roles/${id}/permissions`, {
        token,
        signal,
      })
    ).data
  },
  replaceRolePermissions(
    token: string,
    id: string,
    version: number,
    permissionCodes: string[],
    disallowConsole?: boolean
  ) {
    return request<{ data: Role }>(`/roles/${id}/permissions`, {
      method: "PUT",
      token,
      body: { version, permission_codes: permissionCodes, disallow_console: disallowConsole },
    })
  },
  async createRole(
    token: string,
    body: Pick<Role, "code" | "name" | "status" | "disallow_console">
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
  async resetUserPassword(
    token: string,
    id: string,
    version: number,
    password?: string
  ) {
    const result = await request<{ data: UserActivation } | undefined>(`/users/${id}/reset-password`, {
      method: "POST",
      token,
      body: { version, new_password: password },
    })
    return result?.data
  },
  async createUser(token: string, body: NewUser) {
    return (
      await request<{ data: User & { activation: UserActivation } }>("/users", { method: "POST", token, body })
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
      await request<{ data: { initialized: boolean; theme?: AuthTheme; login_logo?: string; site?: SiteInfo } }>("/setup/status", {
        signal,
      })
    ).data
  },
  setup(body: Record<string, FormDataEntryValue>) {
    return request("/setup", { method: "POST", body })
  },
  activate(body: Record<string, FormDataEntryValue>) {
    return request<void>("/auth/activate", { method: "POST", body })
  },
  async login(body: Record<string, FormDataEntryValue>) {
    return (
      await request<{ data: Credentials }>("phone" in body ? "/auth/sms-login" : "/auth/login", {
        method: "POST",
        body,
      })
    ).data
  },
  async account(token: string, signal?: AbortSignal) {
    return (await request<{ data: Account }>("/me", { token, signal })).data
  },
  async updateProfile(token: string, body: Partial<Pick<Account, "display_name" | "bio" | "profile_links" | "profile_link_icons" | "email" | "birthday" | "phone_number" | "location">> & { current_password?: string; email_code?: string; phone_code?: string }) {
    return (await request<{ data: Account }>("/me", {
      method: "PATCH",
      token,
      body,
    })).data
  },
  async workspace(token: string, signal?: AbortSignal) {
    return (await request<{ data: StoredWorkspace }>("/me/workspace", { token, signal })).data
  },
  async workspaceStats(token: string, widgets: string, signal?: AbortSignal) {
    const query = new URLSearchParams({ widgets })
    return (await request<{ data: Record<string, number> }>(`/me/workspace/stats?${query}`, { token, signal })).data
  },
  async saveWorkspace(token: string, body: Partial<StoredWorkspace>) {
    return (await request<{ data: StoredWorkspace }>("/me/workspace", { method: "PATCH", token, body })).data
  },
  async permissionAccess(token: string, signal: AbortSignal) {
    return (await request<{ data: PermissionAccess }>("/me/permissions", { token, signal }))
      .data
  },
  async watchPermissionAccess(token: string, revision: string, signal: AbortSignal) {
    const response = await request<{ data: PermissionAccess } | undefined>(
      "/me/permissions?watch=" + encodeURIComponent(revision),
      { token, signal }
    )
    return response?.data
  },
  logout(token: string) {
    return request<void>("/auth/logout", { method: "POST", token })
  },
  changePassword(token: string, body: Record<string, FormDataEntryValue>) {
    return request<void>("/me/password", { method: "POST", token, body })
  },
}
