import { useEffect, useRef, useState } from "react"
import { ApiError, mutationFailure, request } from "@/lib/http"

export type ContentProps = {
  token: string
  onExpired: (token: string) => void
  can: (code: string) => boolean
  accountID: string
}
export function useContent<T>(
  path: string,
  { token, onExpired }: Pick<ContentProps, "token" | "onExpired">
) {
  const [revision, refresh] = useState(0)
  const [result, setResult] = useState<{
    path: string
    revision: number
    token: string
    data?: T
    error?: string
  }>()
  const [busy, setBusy] = useState(false)
  const lock = useRef(false)
  const [error, setError] = useState("")
  const reload = () => refresh((x) => x + 1)
  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    request<{ data: T }>(path, { token, signal })
      .then(({ data }) => {
        if (!signal.aborted) setResult({ path, revision, token, data })
      })
      .catch((err: unknown) => {
        if (signal.aborted) return
        if (err instanceof ApiError && err.status === 401) onExpired(token)
        else
          setResult({
            path,
            revision,
            token,
            error:
              err instanceof ApiError ? err.message : "加载失败，请稍后重试。",
          })
      })
    return () => controller.abort()
  }, [path, revision, token, onExpired])
  async function run(action: () => Promise<void>) {
    if (lock.current) return
    lock.current = true
    setBusy(true)
    setError("")
    try {
      await action()
      reload()
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) onExpired(token)
      else {
        const failure = mutationFailure(err)
        setError(failure.message)
        if (failure.stale) reload()
      }
    } finally {
      lock.current = false
      setBusy(false)
    }
  }
  const current =
    result?.token === token &&
    result.revision === revision &&
    result.path === path
  return {
    data: result?.token === token ? result.data : undefined,
    loading: !current,
    loadError: current ? result.error : undefined,
    reload,
    busy,
    error,
    setError,
    run,
  }
}
