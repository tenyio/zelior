export type Entry = {
  id: string
  parent: string
  name: string
  icon?: string
  url: string
  kind: "page" | "link"
  new_window: boolean
}
export type SiteMenu = {
  id: string
  name: string
  version: number
  is_primary: boolean
  items: Entry[]
}
export type Drop = { id: string; zone: "before" | "inside" | "after" }

export function levels(items: Entry[]) {
  const depths = new Map([["", 0]])
  for (const item of items)
    depths.set(item.id, (depths.get(item.parent) ?? Infinity) + 1)
  return depths
}
// Each subtree is a contiguous slice in the stored preorder.
export function subtree(items: Entry[], id: string) {
  const start = items.findIndex((item) => item.id === id)
  if (start < 0) return []
  const ids = new Set([id])
  let end = start + 1
  while (end < items.length && ids.has(items[end].parent)) {
    ids.add(items[end].id)
    end++
  }
  return items.slice(start, end)
}
export function insert(items: Entry[], item: Entry, target?: Drop) {
  const branch = subtree(items, item.id)
  const rest = items.filter((row) => !branch.includes(row))
  const anchor = target ? rest.find((row) => row.id === target.id) : undefined
  if (target && !anchor) return items
  const parent = anchor
    ? target?.zone === "inside"
      ? anchor.id
      : anchor.parent
    : item.parent
  if (parent && !rest.some((row) => row.id === parent)) return items
  let index = rest.length
  if (anchor)
    index =
      rest.indexOf(anchor) +
      (target?.zone === "before" ? 0 : subtree(rest, anchor.id).length)
  else if (branch.length && parent === branch[0].parent)
    index = items.indexOf(branch[0])
  else if (parent)
    index =
      rest.findIndex((row) => row.id === parent) + subtree(rest, parent).length
  rest.splice(index, 0, { ...item, parent }, ...branch.slice(1))
  return rest
}
