import { useCallback, useEffect, useState } from "react"

export type ListPage<T> = {
  data: T[]
  total: number
  page: number
  page_size: number
}

export function useListQuery() {
  const [search, setSearch] = useState(() => window.location.search)
  useEffect(() => {
    const restore = () => setSearch(window.location.search)
    window.addEventListener("popstate", restore)
    return () => window.removeEventListener("popstate", restore)
  }, [])

  const params = new URLSearchParams(search)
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
      setSearch(url.search)
    },
    []
  )

  return {
    params,
    page: Number.isInteger(page) && page >= 1 && page <= 1_000_000 ? page : 1,
    update,
  }
}
