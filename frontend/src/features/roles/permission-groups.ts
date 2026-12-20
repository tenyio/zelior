import type { PermissionOption } from "@/lib/api"

export function permissionGroups(
  permissions: PermissionOption[],
  search: string
) {
  const query = search.trim().toLowerCase()
  const groups = new Map<string, PermissionOption[]>()
  for (const item of permissions) {
    if (
      query &&
      ![item.module, item.title, item.code].some((label) =>
        label.toLowerCase().includes(query)
      )
    )
      continue
    const items = groups.get(item.module) ?? []
    items.push(item)
    groups.set(item.module, items)
  }
  return [...groups.entries()]
}

export function changeable(item: PermissionOption) {
  return item.grantable || (item.assigned && item.super_admin_only === true)
}

export function togglePermissions(
  selected: Set<string>,
  items: PermissionOption[],
  checked: boolean
) {
  const next = new Set(selected)
  for (const item of items) {
    if (!changeable(item)) continue
    if (checked) next.add(item.code)
    else next.delete(item.code)
  }
  return next
}
