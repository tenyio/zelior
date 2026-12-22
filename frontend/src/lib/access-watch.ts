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

// A session owns one long poll. Short refreshes (focus, settings or a
// forbidden action) never tear it down or start a second one.
export function watchAccess(
  token: string,
  revision: string,
  signal: AbortSignal,
  apply: (next: PermissionAccess) => void,
  expired: (token: string) => void,
  failed: (error: unknown) => void = () => {},
  hidden = () => false
) {
  let timer: ReturnType<typeof setTimeout> | undefined
  let retry = 1000
  let watching = false
  let refreshing = false
  let queued = false
  let lastFocus = -Infinity
  let stopped = false
  let generation = 0
  function stop() {
    stopped = true
    clearTimeout(timer)
  }
  function unauthorized(error: unknown) {
    if (!(error instanceof ApiError && error.status === 401)) return false
    stop()
    expired(token)
    return true
  }
  async function check() {
    timer = undefined
    if (stopped || hidden() || watching || !revision) return
    watching = true
    const previous = revision
    let delay = 100
    try {
      const next = await api.watchPermissionAccess(token, previous, signal)
      if (stopped) return
      if (
        next?.revision &&
        revision === previous &&
        next.revision !== previous
      ) {
        generation++
        revision = next.revision
        apply(next)
      }
      retry = 1000
    } catch (error) {
      if (stopped || unauthorized(error)) return
      delay = retry
      retry = Math.min(retry * 2, 15000)
    } finally {
      watching = false
      if (!stopped && !hidden()) timer = setTimeout(check, delay)
    }
  }

  async function refresh(focus = false) {
    if (stopped) return
    if (focus) {
      if (hidden()) return
      const now = performance.now()
      if (now - lastFocus < 500 && (watching || timer || refreshing)) return
      lastFocus = now
    }
    if (refreshing) {
      if (!focus) queued = true
      return
    }
    refreshing = true
    const before = generation
    try {
      const next = await api.permissionAccess(token, signal)
      if (stopped) return
      // A newer watch response beat this read. Recheck instead of
      // restoring a stale permission set or losing a settings refresh.
      if (before !== generation) queued = true
      else {
        revision = next.revision ?? ""
        apply(next)
      }
    } catch (error) {
      if (!stopped && !unauthorized(error) && before === generation)
        failed(error)
    } finally {
      refreshing = false
      if (queued && !stopped) {
        queued = false
        void refresh()
      } else if (!watching && !timer) void check()
    }
  }

  signal.addEventListener("abort", stop, { once: true })
  if (signal.aborted) stop()
  else if (revision) void check()
  else void refresh()
  return { refresh: () => void refresh(), focus: () => void refresh(true) }
}
