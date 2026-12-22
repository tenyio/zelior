import type { NavigationLink, NavigationNode } from "./menu-navigation"

export const systemSettingsHref = "/console/system-settings"

// Only code can register console routes. Account data merely filters them.
export function consoleNavigation<
  T extends NavigationLink & {
    group: string
    permission: string
    superAdminOnly?: boolean
    folder?: string
    folderRoot?: boolean
    tabGroup?: string
  },
>(
  routes: T[],
  permissions: string[],
  superAdmin: boolean,
  homeEnabled = false,
  activeHref = ""
) {
  const grants = new Set(permissions)
  const pages = routes.filter(
    (r) =>
      (r.id !== "theme" || homeEnabled) &&
      (superAdmin ||
        (!r.superAdminOnly &&
          r.permission !== "open:application:manage" &&
          grants.has(r.permission)))
  )
  const groups = new Map<string, NavigationNode[]>()
  const link = ({ id, href, icon, label, searchLabel }: T): NavigationLink => ({
    id,
    href,
    icon,
    label,
    searchLabel,
  })
  // Compose only visible routes. A sole child remains a direct link, even
  // when the account has no permission for the usual first page.
  for (const page of pages) {
    const children = groups.get(page.group) ?? []
    groups.set(page.group, children)
    if (page.tabGroup) {
      const tabs = pages.filter(
        (r) => r.tabGroup === page.tabGroup && r.group === page.group
      )
      if (tabs[0] !== page) continue
      const current = tabs.find((r) => r.href === activeHref) ?? page
      children.push({
        ...link(page),
        label: page.tabGroup,
        href: current.href,
        tabs: tabs.map(link),
      })
    } else if (page.folder) {
      const items = pages.filter(
        (r) => r.folder === page.folder && r.group === page.group
      )
      if (items[0] !== page) continue
      if (items.length === 1) {
        children.push(link(page))
        continue
      }
      const root = items.find((item) => item.folderRoot)
      children.push({
        id: "folder-" + page.id,
        label: page.folder,
        icon: page.icon,
        landing: root && link(root),
        children: items
          .filter((item) => item !== root)
          .map((item) => ({
            ...link(item),
            label: item.searchLabel ?? item.label,
          })),
      })
    } else children.push(link(page))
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
