import { useContext, useState } from "react"
import { ChevronRight } from "lucide-react"
import { Collapsible } from "radix-ui"

import { AdminAppearanceContext } from "./admin-appearance-context"
import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuPortal,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
} from "@/components/ui/sidebar"
import { containsPage, type NavigationNode } from "@/lib/menu-navigation"
import { cn } from "@/lib/utils"

type SideItemProps = {
  node: NavigationNode
  activeHref: string
  compact: boolean
  nested?: boolean
  storageKey?: string
  onNavigate: () => void
}

export function SideNavigationItem(props: SideItemProps) {
  const { node, activeHref, compact, nested, onNavigate } = props
  if ("children" in node) {
    return compact ? (
      <SidebarMenuItem>
        <NavigationDropdown node={node} activeHref={activeHref} compact />
      </SidebarMenuItem>
    ) : (
      <SidebarFolder {...props} node={node} />
    )
  }
  const { href, label, icon: Icon, newWindow } = node
  const link = (
    <PageLink
      href={href}
      newWindow={newWindow}
      aria-current={href === activeHref ? "page" : undefined}
      aria-label={label}
      onClick={onNavigate}
    >
      {Icon && <Icon style={{ color: node.iconColor }} aria-hidden="true" />}
      {(!compact || !Icon) && (
        <span>{compact ? Array.from(label)[0] : label}</span>
      )}
    </PageLink>
  )
  if (nested) {
    return (
      <SidebarMenuSubItem>
        <SidebarMenuSubButton
          asChild
          className="h-8"
          isActive={href === activeHref}
        >
          {link}
        </SidebarMenuSubButton>
      </SidebarMenuSubItem>
    )
  }
  return (
    <SidebarMenuItem>
      <SidebarMenuButton asChild isActive={href === activeHref} tooltip={label}>
        {link}
      </SidebarMenuButton>
    </SidebarMenuItem>
  )
}

type FolderNode = Extract<NavigationNode, { children: NavigationNode[] }>

function SidebarFolder({
  node,
  activeHref,
  nested,
  storageKey,
  onNavigate,
}: SideItemProps & { node: FolderNode }) {
  const active = containsPage(node, activeHref)
  const [open, setOpen] = useState(
    () => active || (!nested && (!storageKey || !sessionStorage.getItem(storageKey)))
  )
  function changeOpen(next: boolean) {
    setOpen(next)
    if (!storageKey) return
    if (next) sessionStorage.removeItem(storageKey)
    else sessionStorage.setItem(storageKey, "1")
  }
  const [currentPage, setCurrentPage] = useState(active ? activeHref : null)
  const page = active ? activeHref : null
  // Reveal a newly visited page without resetting other folders.
  if (page !== currentPage) {
    setCurrentPage(page)
    if (active) setOpen(true)
  }
  const Item = nested ? SidebarMenuSubItem : SidebarMenuItem
  const Icon = node.icon
  const triggerContent = (
    <>
      {Icon && <Icon style={{ color: node.iconColor }} aria-hidden="true" />}
      <span className="min-w-0 truncate">{node.label}</span>
      <ChevronRight
        className={cn(
          "ms-auto transition-transform duration-200 motion-reduce:transition-none",
          open && "rotate-90"
        )}
        aria-hidden="true"
      />
    </>
  )
  return (
    <Collapsible.Root asChild open={open} onOpenChange={changeOpen}>
      <Item>
        <Collapsible.Trigger asChild>
          {nested ? (
            <SidebarMenuSubButton
              asChild
              className="h-8 w-full text-start data-open:bg-sidebar-accent/60"
              isActive={active && !open}
            >
              <button type="button">{triggerContent}</button>
            </SidebarMenuSubButton>
          ) : (
            <SidebarMenuButton
              className="w-full text-start text-xs font-medium text-sidebar-foreground/70 hover:text-sidebar-foreground"
              isActive={active && !open}
            >
              {triggerContent}
            </SidebarMenuButton>
          )}
        </Collapsible.Trigger>
        <Collapsible.Content
          className="overflow-hidden motion-safe:data-open:animate-collapsible-down motion-safe:data-closed:animate-collapsible-up"
          inert={!open}
        >
          <SidebarMenuSub
            className={cn(
              "translate-x-0 gap-0 px-2 py-0",
              nested && "me-0 pe-1"
            )}
          >
            {node.children.map((child) => (
              <SideNavigationItem
                key={child.id}
                node={child}
                activeHref={activeHref}
                compact={false}
                nested
                onNavigate={onNavigate}
              />
            ))}
          </SidebarMenuSub>
        </Collapsible.Content>
      </Item>
    </Collapsible.Root>
  )
}

export function TopNavigationItem({
  node,
  activeHref,
}: {
  node: NavigationNode
  activeHref: string
}) {
  if ("children" in node)
    return <NavigationDropdown node={node} activeHref={activeHref} />
  const { href, label, icon: Icon, newWindow } = node
  return (
    <Button
      asChild
      variant="ghost"
      className={cn(href === activeHref && "bg-accent text-accent-foreground")}
    >
      <PageLink
        href={href}
        newWindow={newWindow}
        aria-current={href === activeHref ? "page" : undefined}
      >
        {Icon && <Icon style={{ color: node.iconColor }} aria-hidden="true" />}
        {label}
      </PageLink>
    </Button>
  )
}

function NavigationDropdown({
  node,
  activeHref,
  compact,
}: {
  node: FolderNode
  activeHref: string
  compact?: boolean
}) {
  const sidebarSide = useContext(AdminAppearanceContext)?.sidebarSide
  const active = containsPage(node, activeHref)
  const Icon = node.icon
  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        {compact ? (
          <SidebarMenuButton
            isActive={active}
            tooltip={node.label}
            aria-label={node.label}
          >
            {Icon ? (
              <Icon style={{ color: node.iconColor }} aria-hidden="true" />
            ) : (
              <span>{Array.from(node.label)[0]}</span>
            )}
          </SidebarMenuButton>
        ) : (
          <Button
            variant="ghost"
            className={cn(active && "bg-accent text-accent-foreground")}
          >
            {Icon && (
              <Icon style={{ color: node.iconColor }} aria-hidden="true" />
            )}
            {node.label}
          </Button>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="start"
        side={compact ? (sidebarSide === "right" ? "left" : "right") : "bottom"}
        className={cn(compact && "w-44")}
      >
        {compact && (
          <>
            <DropdownMenuLabel>{node.label}</DropdownMenuLabel>
            <DropdownMenuSeparator />
          </>
        )}
        {node.children.map((child) => (
          <NavigationDropdownItem
            key={child.id}
            node={child}
            activeHref={activeHref}
          />
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function NavigationDropdownItem({
  node,
  activeHref,
}: {
  node: NavigationNode
  activeHref: string
}) {
  if ("children" in node) {
    const Icon = node.icon
    return (
      <DropdownMenuSub>
        <DropdownMenuSubTrigger>
          {Icon && (
            <Icon style={{ color: node.iconColor }} aria-hidden="true" />
          )}
          <span className="min-w-0 wrap-break-word">{node.label}</span>
        </DropdownMenuSubTrigger>
        <DropdownMenuPortal>
          <DropdownMenuSubContent>
            {node.children.map((child) => (
              <NavigationDropdownItem
                key={child.id}
                node={child}
                activeHref={activeHref}
              />
            ))}
          </DropdownMenuSubContent>
        </DropdownMenuPortal>
      </DropdownMenuSub>
    )
  }
  const { href, label, icon: Icon, newWindow } = node
  return (
    <DropdownMenuItem asChild className="aria-[current=page]:bg-secondary">
      <PageLink
        href={href}
        newWindow={newWindow}
        aria-current={href === activeHref ? "page" : undefined}
      >
        {Icon && <Icon style={{ color: node.iconColor }} aria-hidden="true" />}
        <span className="min-w-0 wrap-break-word">{label}</span>
      </PageLink>
    </DropdownMenuItem>
  )
}
