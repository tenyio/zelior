import { useCallback } from "react"

import { usePageSearch } from "@/lib/page-location"

export const pageSizeOptions = [10, 20, 30, 40, 50]

export type ListPage<T> = {
  data: T[]
  total: number
  page: number
  page_size: number
}

export function useListQuery() {
  const params = new URLSearchParams(usePageSearch())
  const page = Number(params.get("page"))

  const update = useCallback(
    (fields: Record<string, string>, replace = false) => {
      const url = new URL(window.location.href)
      for (const [name, value] of Object.entries(fields)) {
        if (value) url.searchParams.set(name, value)
        else url.searchParams.delete(name)
      }
      if (url.search === window.location.search) return
      if (replace) window.history.replaceState(window.history.state, "", url)
      else window.history.pushState(window.history.state, "", url)
      window.dispatchEvent(new PopStateEvent("popstate", { state: window.history.state }))
    },
    []
  )

  return {
    params,
    page: Number.isInteger(page) && page >= 1 && page <= 1_000_000 ? page : 1,
    update,
  }
}
