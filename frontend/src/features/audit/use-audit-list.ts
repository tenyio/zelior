import { useEffect, useState } from "react"
import { useDefaultPageSize } from "@/hooks/use-default-page-size"

import { ApiError } from "@/lib/api"
import { pageSizeOptions, useListQuery, type ListPage } from "@/lib/list-query"

function dateBoundary(value: string, nextDay: boolean) {
  if (
    !/^\d{4}-\d{2}-\d{2}$/.test(value) ||
    value < "0001-01-01" ||
    value > "9998-12-31"
  )
    return undefined
  const calendar = new Date(`${value}T00:00:00Z`)
  if (!Number.isFinite(calendar.getTime()) || !calendar.toISOString().startsWith(value))
    return undefined
  const date = new Date(`${value}T00:00:00`)
  if (nextDay) date.setDate(date.getDate() + 1)
  return date.toISOString()
}

export function useAuditList<T, F extends Record<string, string>>(
  token: string,
  initial: F,
  load: (
    token: string,
    params: URLSearchParams,
    signal: AbortSignal
  ) => Promise<ListPage<T>>,
  onExpired: (token: string) => void
) {
  const { params, page, update } = useListQuery()
  const filters = Object.fromEntries(
    Object.keys(initial).map((field) => [field, params.get(field) ?? initial[field]])
  )
  const defaultPageSize = useDefaultPageSize()
  const requestedSize = Number(params.get("page_size"))
  const pageSize = pageSizeOptions.includes(requestedSize)
    ? requestedSize
    : defaultPageSize
  const [revision, setRevision] = useState(0)
  const [response, setResponse] = useState<{
    key: string
    result?: ListPage<T>
    error?: string
  }>()
  const { from, to, ...fields } = filters
  const fromBoundary = from ? dateBoundary(from, false) : undefined
  const toBoundary = to ? dateBoundary(to, true) : undefined
  const dateError =
    (from && !fromBoundary) || (to && !toBoundary)
      ? "日期格式无效，请重新选择。"
      : from && to && from > to
        ? "结束日期不能早于开始日期。"
        : undefined
  const query = new URLSearchParams({
    page: String(page),
    page_size: String(pageSize),
  })
  for (const [key, value] of Object.entries(fields)) {
    if (value) query.set(key, value)
  }
  if (fromBoundary) query.set("from", fromBoundary)
  if (toBoundary) query.set("to", toBoundary)
  const queryString = query.toString()
  const requestKey = JSON.stringify([token, queryString, revision])

  useEffect(() => {
    if (dateError) return
    const controller = new AbortController()
    load(token, new URLSearchParams(queryString), controller.signal)
      .then((result) => {
        if (controller.signal.aborted) return
        const lastPage = Math.max(1, Math.ceil(result.total / result.page_size))
        if (page > lastPage)
          update({ page: lastPage === 1 ? "" : String(lastPage) }, true)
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
    dateError,
    load,
    onExpired,
    page,
    queryString,
    requestKey,
    token,
    update,
  ])

  return {
    filters,
    params,
    update,
    applyFilters: (next: F) => update({ ...next, page: "" }, true),
    list: {
      result:
        !dateError && response?.key === requestKey
          ? response.result
          : undefined,
      loading: !dateError && response?.key !== requestKey,
      error: dateError ?? (response?.key === requestKey ? response.error : undefined),
      onRefresh: () => setRevision((value) => value + 1),
      onPageChange: (next: number) =>
        update({ page: next === 1 ? "" : String(next) }),
      onPageSizeChange: (size: number) => update({ page_size: String(size), page: "" }),
    },
  }
}
