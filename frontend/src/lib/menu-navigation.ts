import type { LucideIcon } from "lucide-react"

export type NavigationLink = {
  id: string
  href: string
  label: string
  searchLabel?: string
  tabs?: NavigationLink[]
  icon?: LucideIcon
}

export type NavigationNode =
  | NavigationLink
  | {
      id: string
      label: string
      icon?: LucideIcon
      landing?: NavigationLink
      children: NavigationNode[]
    }

export type NavigationSearchGroup = {
  id: string | null
  label?: string
  items: NavigationLink[]
}

export function containsPage(node: NavigationNode, href: string): boolean {
  return "href" in node
    ? node.href === href
    : node.landing?.href === href ||
        node.children.some((child) => containsPage(child, href))
}

export function navigationSearchGroups(nodes: NavigationNode[]) {
  const groups: NavigationSearchGroup[] = []
  function visit(items: NavigationNode[], id: string | null, label?: string) {
    let group: NavigationSearchGroup | undefined
    for (const item of items) {
      if ("children" in item) {
        visit(
          item.landing ? [item.landing, ...item.children] : item.children,
          item.id,
          label ? `${label} / ${item.label}` : item.label
        )
      } else {
        if (!group) {
          group = { id, label, items: [] }
          groups.push(group)
        }
        group.items.push(...(item.tabs ?? [item]))
      }
    }
  }
  visit(nodes, null)
  return groups
}
