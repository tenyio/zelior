import type { ListPage } from "./list-query"

// Tree expansion reshapes the current page using the original row objects.
// Never carry a selection to hidden items or a fresh response with new versions.
export function retainSelection<T>(
  previous: ListPage<T>,
  next: ListPage<T> | undefined,
  ids: string[],
  rowKey: (row: T) => string
) {
  if (
    !next ||
    previous.page !== next.page ||
    previous.page_size !== next.page_size
  )
    return []
  const original = new Set(previous.data)
  const selected = new Set(ids)
  return next.data
    .filter((row) => original.has(row) && selected.has(rowKey(row)))
    .map(rowKey)
}
