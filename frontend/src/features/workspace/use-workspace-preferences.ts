import { useEffect, useState } from "react"
import { api, ApiError } from "@/lib/api"
import { legacyPatch, type StoredWorkspace } from "./workspace-layout"

async function readWorkspace(
  accountID: string,
  token: string,
  pages: string,
  signal: AbortSignal
) {
  const remote = await api.workspace(token, signal)
  const key = "zelior.workspace.preferences." + accountID
  let raw: string | null
  try {
    raw = localStorage.getItem(key)
  } catch {
    return remote
  }
  if (!raw || signal.aborted) return remote
  // A legacy browser may seed an empty device once, but never supersede a remote edit.
  const changes = legacyPatch(remote, raw, pages.split(","))
  let result = remote
  if (changes.desktop || changes.mobile) {
    try {
      result = await api.saveWorkspace(token, changes)
    } catch (error) {
      if (error instanceof ApiError && error.status === 409)
        return api.workspace(token, signal)
      throw error
    }
  }
  try {
    localStorage.removeItem(key)
  } catch {
    /* A stored version prevents a second import. */
  }
  return result
}

export function useWorkspacePreferences(
  accountID: string,
  token: string,
  pages: string,
  editing: boolean,
  onExpired: (token: string) => void
) {
  const [saved, setSaved] = useState<StoredWorkspace>()
  const [loadedPages, setLoadedPages] = useState<string>()
  const [error, setError] = useState("")
  const [revision, setRevision] = useState(0)
  useEffect(() => {
    if (editing) return
    const controller = new AbortController()
    const { signal } = controller
    let busy = false
    async function sync() {
      if (busy || signal.aborted) return
      busy = true
      try {
        const data = await readWorkspace(accountID, token, pages, signal)
        if (!signal.aborted) {
          setLoadedPages(pages)
          setSaved(data)
          setError("")
        }
      } catch (e) {
        if (signal.aborted) return
        if (e instanceof ApiError && e.status === 401) onExpired(token)
        else
          setError(
            e instanceof ApiError ? e.message : "无法同步工作台布局，请重试。"
          )
      } finally {
        busy = false
      }
    }
    function refreshVisible() {
      if (document.visibilityState === "visible") void sync()
    }
    void sync()
    window.addEventListener("focus", refreshVisible)
    document.addEventListener("visibilitychange", refreshVisible)
    const timer = window.setInterval(refreshVisible, 30000)
    return () => {
      controller.abort()
      window.removeEventListener("focus", refreshVisible)
      document.removeEventListener("visibilitychange", refreshVisible)
      clearInterval(timer)
    }
  }, [accountID, token, pages, editing, onExpired, revision])
  return {
    saved,
    setSaved,
    permissionsChanged: loadedPages !== undefined && loadedPages !== pages,
    error,
    reload: () => setRevision((v) => v + 1),
  }
}
