export function orderMenuTree<
  T extends { id: string; parent_id: string | null },
>(menus: T[]) {
  const children = new Map<string | null, T[]>()
  for (const menu of menus) {
    const siblings = children.get(menu.parent_id) ?? []
    siblings.push(menu)
    children.set(menu.parent_id, siblings)
  }
  const ids = new Set(menus.map((menu) => menu.id))
  const visited = new Set<string>()
  const ordered: { menu: T; depth: number }[] = []

  function visit(root: T) {
    const pending = [{ menu: root, depth: 0 }]
    while (pending.length > 0) {
      const current = pending.pop()!
      if (visited.has(current.menu.id)) continue
      visited.add(current.menu.id)
      ordered.push(current)
      const descendants = children.get(current.menu.id) ?? []
      for (let index = descendants.length - 1; index >= 0; index--) {
        pending.push({ menu: descendants[index], depth: current.depth + 1 })
      }
    }
  }

  for (const menu of menus) {
    if (menu.parent_id === null || !ids.has(menu.parent_id)) visit(menu)
  }
  for (const menu of menus) visit(menu)
  return ordered
}
