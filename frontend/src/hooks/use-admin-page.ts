import { useEffect, useMemo, useState } from "react"

import { ApiError } from "@/lib/http"
import type { ListPage } from "@/lib/list-query"

type PageRequest<T> = {
  load: (
    token: string,
    params: URLSearchParams,
    signal: AbortSignal
  ) => Promise<ListPage<T>>
  token: string
  onExpired: (token: string) => void
  filters: Record<string, string>
  page: number
  pageSize: number
  setPage: (page: number) => void
  revision: number
  permissionRevision?: string
  fallback: string
}

export function useAdminPage<T>({
  load,
  token,
  onExpired,
  filters,
  page,
  pageSize,
  setPage,
  revision,
  permissionRevision,
  fallback,
}: PageRequest<T>) {
  // A permission refresh or account change must also hide the previous rows.
  const request = useMemo(
    () => ({
      load,
      token,
      filters,
      page,
      pageSize,
      revision,
      permissionRevision,
    }),
    [load, token, filters, page, pageSize, revision, permissionRevision]
  )
  const [response, setResponse] = useState<{
    request: typeof request
    result?: ListPage<T>
    error?: string
  }>()

  useEffect(() => {
    const controller = new AbortController()
    const { load, token, filters, page, pageSize } = request
    const params = new URLSearchParams({
      page: String(page),
      page_size: String(pageSize),
    })
    for (const [key, value] of Object.entries(filters)) {
      if (value) params.set(key, value)
    }
    void load(token, params, controller.signal)
      .then((result) => {
        if (controller.signal.aborted) return
        const lastPage = Math.max(1, Math.ceil(result.total / result.page_size))
        if (page > lastPage) setPage(lastPage)
        else setResponse({ request, result })
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return
        if (error instanceof ApiError && error.status === 401) onExpired(token)
        else
          setResponse({
            request,
            error: error instanceof ApiError ? error.message : fallback,
          })
      })
    return () => controller.abort()
  }, [request, onExpired, setPage, fallback])

  return response?.request === request ? response : undefined
}
