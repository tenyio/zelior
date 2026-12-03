import { useEffect, useState } from "react"

import { ApiError } from "@/lib/api"
import type { ListPage } from "@/lib/list-query"

function dateBoundary(value: string, nextDay: boolean) {
  const date = new Date(`${value}T00:00:00`)
  if (nextDay) date.setDate(date.getDate() + 1)
  return date.toISOString()
}

export function useAuditList<
  T,
  F extends Record<string, string> & { from: string; to: string },
>(
  token: string,
  initial: F,
  load: (
    token: string,
    params: URLSearchParams,
    signal: AbortSignal
  ) => Promise<ListPage<T>>,
  onExpired: (token: string) => void
) {
  const [filters, setFilters] = useState(initial)
  const [page, setPage] = useState(1)
  const [pageSize, setPageSize] = useState(10)
  const [revision, setRevision] = useState(0)
  const [response, setResponse] = useState<{
    key: string
    result?: ListPage<T>
    error?: string
  }>()
  const requestKey = JSON.stringify([token, filters, page, pageSize, revision])
  const invalidRange =
    !!filters.from && !!filters.to && filters.from > filters.to

  useEffect(() => {
    if (invalidRange) return
    const controller = new AbortController()
    const { from, to, ...fields } = filters
    const params = new URLSearchParams({
      page: String(page),
      page_size: String(pageSize),
    })
    for (const [key, value] of Object.entries(fields)) {
      if (value) params.set(key, value)
    }
    if (from) params.set("from", dateBoundary(from, false))
    if (to) params.set("to", dateBoundary(to, true))
    load(token, params, controller.signal)
      .then((result) => {
        if (controller.signal.aborted) return
        const lastPage = Math.max(1, Math.ceil(result.total / result.page_size))
        if (page > lastPage) setPage(lastPage)
        else setResponse({ key: requestKey, result })
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return
        if (error instanceof ApiError && error.status === 401) onExpired(token)
        else
          setResponse({
            key: requestKey,
            error: error instanceof ApiError ? error.message : "无法加载日志。",
          })
      })
    return () => controller.abort()
  }, [
    filters,
    invalidRange,
    load,
    onExpired,
    page,
    pageSize,
    requestKey,
    token,
  ])

  return {
    applyFilters(next: F) {
      setFilters(next)
      setPage(1)
    },
    list: {
      result:
        !invalidRange && response?.key === requestKey
          ? response.result
          : undefined,
      loading: !invalidRange && response?.key !== requestKey,
      error: invalidRange
        ? "结束日期不能早于开始日期。"
        : response?.key === requestKey
          ? response.error
          : undefined,
      onRefresh: () => setRevision((value) => value + 1),
      onPageChange: setPage,
      onPageSizeChange: (size: number) => {
        setPageSize(size)
        setPage(1)
      },
    },
  }
}
