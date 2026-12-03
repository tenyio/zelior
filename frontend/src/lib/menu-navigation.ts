import type { LucideIcon } from "lucide-react"

import type { MenuAccess } from "@/lib/api"
import { findMenuIcon } from "@/lib/menu-icons"

export type NavigationLink = {
  id: string
  href: string
  label: string
  icon?: LucideIcon
  iconColor?: string
  newWindow?: boolean
}

type EmbeddedPage = NavigationLink & { url: string }

export type NavigationNode =
  | NavigationLink
  | {
      id: string
      label: string
      icon?: LucideIcon
      iconColor?: string
      children: NavigationNode[]
    }

export type NavigationSearchGroup = {
  id: string | null
  label?: string
  items: NavigationLink[]
}

export function menuNavigation<
  T extends { href: string; permission: string; icon: LucideIcon },
>(
  menus: MenuAccess["menus"],
  routes: T[],
  can: (permission: string) => boolean
) {
  const children = new Map<string | null, MenuAccess["menus"]>()
  for (const menu of menus) {
    const siblings = children.get(menu.parent_id) ?? []
    siblings.push(menu)
    children.set(menu.parent_id, siblings)
  }
  const pages: (T & NavigationLink)[] = []
  const frames: EmbeddedPage[] = []
  function visit(parent: string | null) {
    const nodes: NavigationNode[] = []
    for (const menu of children.get(parent) ?? []) {
      const icon = findMenuIcon(menu.icon)?.Icon
      const iconColor = menu.icon_color ?? undefined
      if (menu.kind === "CATALOG") {
        const descendants = visit(menu.id)
        if (descendants.length) {
          nodes.push({
            id: menu.id,
            label: menu.title,
            icon,
            iconColor,
            children: descendants,
          })
        }
      } else if (
        menu.open_mode === "IFRAME" ||
        menu.open_mode === "NEW_WINDOW"
      ) {
        // The menu response only includes pages granted to the current account.
        const url = externalMenuURL(menu.target_url)
        if (!url) continue
        if (menu.open_mode === "NEW_WINDOW") {
          nodes.push({
            id: menu.id,
            label: menu.title,
            href: url,
            icon,
            iconColor,
            newWindow: true,
          })
        } else {
          const frame = {
            id: menu.id,
            label: menu.title,
            href: `/embedded/${menu.id}`,
            icon,
            iconColor,
            url,
          }
          frames.push(frame)
          nodes.push(frame)
        }
      } else {
        const path = menu.route_path?.replace(/^#/, "/")
        const page = routes.find(
          ({ href, permission }) =>
            href === path && permission === menu.permission_code
        )
        if (page && can(page.permission)) {
          const link = {
            id: menu.id,
            href: page.href,
            label: menu.title,
            icon,
            iconColor,
          }
          pages.push({ ...page, ...link, icon: icon ?? page.icon })
          nodes.push(link)
        }
      }
    }
    return nodes
  }
  return { nodes: visit(null), pages, frames }
}

function externalMenuURL(value: string | null) {
  if (!value) return
  try {
    const url = new URL(value)
    if (
      (url.protocol === "https:" || url.protocol === "http:") &&
      !url.username &&
      !url.password
    ) {
      return url.href
    }
  } catch {
    return
  }
}

export function containsPage(node: NavigationNode, href: string): boolean {
  return "href" in node
    ? node.href === href
    : node.children.some((child) => containsPage(child, href))
}

export function navigationSearchGroups(nodes: NavigationNode[]) {
  const groups: NavigationSearchGroup[] = []
  function visit(items: NavigationNode[], id: string | null, label?: string) {
    let group: NavigationSearchGroup | undefined
    for (const item of items) {
      if ("children" in item) {
        visit(
          item.children,
          item.id,
          label ? `${label} / ${item.label}` : item.label
        )
      } else {
        if (!group) {
          group = { id, label, items: [] }
          groups.push(group)
        }
        group.items.push(item)
      }
    }
  }
  visit(nodes, null)
  return groups
}
