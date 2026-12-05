import type { DictionaryItem, DictionaryRecord } from "@/lib/api"

export function itemPath(value: string) {
  const segments = value.split("/")
  return segments.every(Boolean) ? segments : [value]
}

export function buildItemTree(rows: DictionaryRecord[]) {
  const items = rows.filter((row): row is DictionaryItem => "value" in row)
  const itemsByValue = new Map(items.map((item) => [item.value, item]))
  const children = new Map<string | undefined, DictionaryItem[]>()
  const parents = new Map<string, string>()
  for (const row of items) {
    const path = itemPath(row.value)
    const parent = path.length > 1 ? path.slice(0, -1).join("/") : undefined
    const parentKey = parent && itemsByValue.has(parent) ? parent : undefined
    if (parentKey) parents.set(row.value, parentKey)
    const siblings = children.get(parentKey)
    if (siblings) siblings.push(row)
    else children.set(parentKey, [row])
  }
  return { itemsByValue, children, parents }
}

export function visibleItems(
  tree: ReturnType<typeof buildItemTree>,
  expanded: Set<string>,
  keyword: string,
  status: string,
) {
  const term = keyword.toLowerCase()
  const filtering = Boolean(term || status)
  const rows: DictionaryItem[] = []
  function visit(parent?: string) {
    for (const row of tree.children.get(parent) ?? []) {
      const matches = (!status || row.status === status) &&
        (!term || row.value.toLowerCase().includes(term) || row.label.toLowerCase().includes(term))
      if (matches) rows.push(row)
      if (filtering || expanded.has(row.value)) visit(row.value)
    }
  }
  visit()
  return rows
}

export function parentLabels(tree: ReturnType<typeof buildItemTree>, value: string) {
  const labels: string[] = []
  for (let parent = tree.parents.get(value); parent; parent = tree.parents.get(parent)) {
    labels.push(tree.itemsByValue.get(parent)!.label)
  }
  return labels.reverse().join(" / ")
}
