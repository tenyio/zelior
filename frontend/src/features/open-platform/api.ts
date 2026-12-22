import { request } from "../../lib/http.ts"
import type { ListPage } from "@/lib/list-query"

export type OpenClientKind = "DESKTOP" | "WEB" | "SPA"

export type OpenClientInput = {
  name: string
  kind: OpenClientKind
  enabled: boolean
  redirect_uris: string[]
  origins: string[]
  scopes: string[]
}

export type OpenClient = OpenClientInput & {
  id: string
  client_id: string
  version: number
}

export type OpenApplication = {
  id: string
  name: string
  enabled: boolean
  version: number
  clients: OpenClient[]
}

export type OpenGrant = {
  id: string
  username: string
  scopes: string
  created_at: string
  expires_at: string
}

export const openApi = {
  openApplications(token: string, params: URLSearchParams, signal: AbortSignal) {
    return request<ListPage<OpenApplication>>(`/open-applications?${params}`, { token, signal })
  },
  async saveOpenApplication(token: string, body: { name: string; enabled: boolean; version?: number }, id?: string) {
    return (await request<{ data: OpenApplication }>(id ? `/open-applications/${id}` : "/open-applications", {
      token, body, method: id ? "PUT" : "POST",
    })).data
  },
  deleteOpenApplication(token: string, app: Pick<OpenApplication, "id" | "version">) {
    return request<void>(`/open-applications/${app.id}?version=${app.version}`, { token, method: "DELETE" })
  },
  async saveOpenClient(token: string, app: string, body: OpenClientInput & { version?: number }, id?: string) {
    const path = `/open-applications/${app}/clients`
    return (await request<{ data: OpenClient & { client_secret?: string } }>(id ? `${path}/${id}` : path, {
      token, body, method: id ? "PUT" : "POST",
    })).data
  },
  deleteOpenClient(token: string, app: string, client: Pick<OpenClient, "id" | "version">) {
    return request<void>(`/open-applications/${app}/clients/${client.id}?version=${client.version}`, { token, method: "DELETE" })
  },
  async rotateOpenSecret(token: string, app: string, client: OpenClient) {
    return (await request<{ data: OpenClient & { client_secret: string } }>(
      `/open-applications/${app}/clients/${client.id}/rotate`,
      { token, method: "POST", body: { version: client.version } },
    )).data
  },
  async openGrants(token: string, client: string, after: string, signal: AbortSignal) {
    return (await request<{ data: OpenGrant[] }>(
      `/open-applications/clients/${client}/grants?after=${encodeURIComponent(after)}`, { token, signal },
    )).data
  },
  revokeOpenGrant(token: string, client: string, grant: string) {
    return request<void>(`/open-applications/clients/${client}/grants/${grant}`, { token, method: "DELETE" })
  },
}
