import { api, ApiError, type PermissionAccess } from "./api.ts"

// Close stale editors/details only in modules that lost capabilities.
// New grants and unrelated changes must not clear another form's draft.
export function revokedScopes(
  previous:
    { access?: PermissionAccess; revoked?: Record<string, number> } | undefined,
  access: PermissionAccess
) {
  const revoked = { ...previous?.revoked }
  const granted = new Set(access.permissions)
  for (const code of previous?.access?.permissions ?? []) {
    if (granted.has(code)) continue
    const scope = code.split(":").slice(0, 2).join(":")
    revoked[scope] = (revoked[scope] ?? 0) + 1
  }
  return revoked
}

export function watchAccess(
  token: string,
  revision: string,
  signal: AbortSignal,
  apply: (next: PermissionAccess) => void,
  expired: (token: string) => void
) {
  let timer: ReturnType<typeof setTimeout>
  let retry = 1000
  async function check() {
    if (signal.aborted) return
    try {
      const next = await api.watchPermissionAccess(token, revision, signal)
      if (signal.aborted) return
      if (next) {
        if (!next.revision || next.revision === revision) return
        revision = next.revision
        apply(next)
      }
      retry = 1000
      timer = setTimeout(check, 100)
    } catch (error) {
      if (signal.aborted) return
      if (error instanceof ApiError && error.status === 401)
        return expired(token)
      timer = setTimeout(check, retry)
      retry = Math.min(retry * 2, 15000)
    }
  }
  signal.addEventListener("abort", () => clearTimeout(timer), { once: true })
  void check()
}
