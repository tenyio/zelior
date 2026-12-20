import type { NavigationLink, NavigationNode } from "./menu-navigation"

export const systemSettingsHref = "/parameters?tab=settings"

// Only code can register console routes. Account data merely filters them.
export function consoleNavigation<
  T extends NavigationLink & {
    group: string
    permission: string
    superAdminOnly?: boolean
  },
>(routes: T[], permissions: string[], superAdmin: boolean) {
  const grants = new Set(permissions)
  const pages = routes.filter(
    (r) =>
      superAdmin ||
      (!r.superAdminOnly &&
        r.permission !== "open:application:manage" &&
        grants.has(r.permission))
  )
  const groups = new Map<string, NavigationLink[]>()
  for (const page of pages) {
    const children = groups.get(page.group) ?? []
    const { id, href, icon, label, searchLabel } = page
    children.push(
      href === "/parameters" && superAdmin
        ? {
            id,
            icon,
            label: "设置",
            href: systemSettingsHref,
            searchLabel: "系统设置",
          }
        : { id, href, icon, label, searchLabel }
    )
    groups.set(page.group, children)
  }
  const nodes: NavigationNode[] = Array.from(groups, ([label, children]) => ({
    id: label,
    label,
    children,
  }))
  return {
    nodes,
    pages: pages.map((page) => ({
      ...page,
      label: page.searchLabel ?? page.label,
    })),
  }
}
