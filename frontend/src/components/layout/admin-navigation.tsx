import { useContext, useState } from "react"
import { ChevronRight } from "lucide-react"
import { Collapsible } from "radix-ui"

import { AdminAppearanceContext } from "./admin-appearance-context"
import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuChevron,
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
import {
  containsPage,
  type NavigationNode,
  type NavigationLink,
} from "@/lib/menu-navigation"
import { cn } from "@/lib/utils"

const subLinkClass =
  "h-8 gap-2.5 px-3 data-active:font-medium data-active:before:absolute data-active:before:start-0 data-active:before:h-4 data-active:before:w-0.5 data-active:before:rounded-full data-active:before:bg-sidebar-primary"

type SideItemProps = {
  node: NavigationNode
  activeHref: string
  compact: boolean
  nested?: boolean
  accountID: string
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
  const { href, label, icon: Icon } = node
  const link = (
    <PageLink
      href={href}
      aria-current={href === activeHref ? "page" : undefined}
      aria-label={label}
      onClick={onNavigate}
    >
      {Icon && <Icon aria-hidden="true" />}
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
          className={subLinkClass}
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
  accountID,
  onNavigate,
}: SideItemProps & { node: FolderNode }) {
  const active = containsPage(node, activeHref)
  // Groups default to open, submenus to closed. Remember explicit changes
  // across route loads and mobile drawer remounts within this tab.
  const storageKey = `zelior.sidebar.${nested ? "open" : "closed"}.${accountID}.${node.id}`
  const [open, setOpen] = useState(() => {
    const changed = sessionStorage.getItem(storageKey) === "1"
    return nested ? changed : active || !changed
  })
  function changeOpen(next: boolean) {
    setOpen(next)
    if (next === nested) sessionStorage.setItem(storageKey, "1")
    else sessionStorage.removeItem(storageKey)
  }
  const [currentPage, setCurrentPage] = useState(active ? activeHref : null)
  const page = active ? activeHref : null
  // Only the top-level group follows navigation. Submenus follow the arrow.
  if (page !== currentPage) {
    setCurrentPage(page)
    if (active && !nested) setOpen(true)
  }
  const Item = nested ? SidebarMenuSubItem : SidebarMenuItem
  const Icon = node.icon
  const landing = node.landing
  const arrow = (
    <ChevronRight
      className={cn(
        "size-4 transition-transform duration-200 motion-reduce:transition-none",
        open && "rotate-90"
      )}
      aria-hidden="true"
    />
  )
  const triggerContent = (
    <>
      {Icon && <Icon aria-hidden="true" />}
      <span className="min-w-0 flex-1 truncate">{node.label}</span>
      {arrow}
    </>
  )
  return (
    <Collapsible.Root asChild open={open} onOpenChange={changeOpen}>
      <Item className={cn(!nested && "mt-1.5")}>
        {landing ? (
          <div className="group/nav-row relative">
            <SidebarMenuSubButton
              asChild
              className={cn(
                subLinkClass,
                "pe-10 group-hover/nav-row:bg-sidebar-accent group-hover/nav-row:text-sidebar-accent-foreground"
              )}
              isActive={landing.href === activeHref || (active && !open)}
            >
              <PageLink
                href={landing.href}
                aria-current={landing.href === activeHref ? "page" : undefined}
                onClick={onNavigate}
              >
                {Icon && <Icon aria-hidden="true" />}
                <span>{node.label}</span>
              </PageLink>
            </SidebarMenuSubButton>
            <Collapsible.Trigger
              type="button"
              aria-label={`${open ? "收起" : "展开"}${node.label}子菜单`}
              className="group/arrow absolute inset-y-0 end-0 grid w-10 cursor-pointer place-items-center rounded-md outline-hidden focus-visible:ring-2 focus-visible:ring-sidebar-ring focus-visible:ring-inset"
            >
              <span className="grid size-5 place-items-center rounded-full transition-colors group-hover/arrow:bg-sidebar-foreground/10 group-data-[state=open]/arrow:bg-sidebar-foreground/5 [&>svg]:size-3.5">
                {arrow}
              </span>
            </Collapsible.Trigger>
          </div>
        ) : (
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
                className="group/folder w-full px-3 text-start font-medium text-sidebar-foreground/65 hover:text-sidebar-foreground [&>svg:last-child]:size-3.5 [&>svg:last-child]:opacity-50"
                isActive={active && !open}
              >
                {triggerContent}
              </SidebarMenuButton>
            )}
          </Collapsible.Trigger>
        )}
        <Collapsible.Content
          className="overflow-hidden motion-safe:data-open:animate-collapsible-down motion-safe:data-closed:animate-collapsible-up"
          inert={!open}
        >
          <SidebarMenuSub
            className={cn(
              "mx-0 translate-x-0 gap-0 border-l-0 px-0 py-0",
              nested && "ms-[1.625rem] py-0.5"
            )}
          >
            {node.children.map((child) => (
              <SideNavigationItem
                key={child.id}
                node={child}
                activeHref={activeHref}
                compact={false}
                accountID={accountID}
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
  const { href, label, icon: Icon } = node
  return (
    <Button
      asChild
      variant="ghost"
      className={cn(href === activeHref && "bg-accent text-accent-foreground")}
    >
      <PageLink
        href={href}
        aria-current={href === activeHref ? "page" : undefined}
      >
        {Icon && <Icon aria-hidden="true" />}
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
  const Icon =
    node.icon ??
    (compact ? node.children.find((child) => child.icon)?.icon : undefined)
  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        {compact ? (
          <SidebarMenuButton
            isActive={active}
            className="justify-center group-data-[collapsible=icon]:p-0!"
            tooltip={node.label}
            aria-label={node.label}
          >
            {Icon ? (
              <Icon aria-hidden="true" />
            ) : (
              <span className="shrink-0 text-xs">
                {Array.from(node.label).slice(-2).join("")}
              </span>
            )}
          </SidebarMenuButton>
        ) : (
          <Button
            variant="ghost"
            className={cn(active && "bg-accent text-accent-foreground")}
          >
            {Icon && <Icon aria-hidden="true" />}
            {node.label}
            <DropdownMenuChevron />
          </Button>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="start"
        side={compact ? (sidebarSide === "right" ? "left" : "right") : "bottom"}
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
        {node.landing ? (
          <div className="flex items-center rounded-md focus-within:bg-accent hover:bg-accent has-[[aria-current=page]]:bg-secondary has-[[data-state=open]]:bg-accent">
            <DropdownLink node={node.landing} activeHref={activeHref} />
            <DropdownMenuSubTrigger
              aria-label={`展开${node.label}子菜单`}
              className="size-9 shrink-0 justify-center p-0 [&>svg]:ml-0 [&>svg]:size-5 [&>svg]:rounded-full [&>svg]:p-0.5 hover:[&>svg]:bg-foreground/10 data-open:[&>svg]:bg-foreground/5"
            />
          </div>
        ) : (
          <DropdownMenuSubTrigger>
            {Icon && <Icon aria-hidden="true" />}
            <span className="min-w-0 truncate">{node.label}</span>
          </DropdownMenuSubTrigger>
        )}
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
  return <DropdownLink node={node} activeHref={activeHref} />
}

function DropdownLink({
  node,
  activeHref,
}: {
  node: NavigationLink
  activeHref: string
}) {
  const { href, label, icon: Icon } = node
  return (
    <DropdownMenuItem
      asChild
      className="min-w-0 flex-1 aria-[current=page]:bg-secondary"
    >
      <PageLink
        href={href}
        aria-current={href === activeHref ? "page" : undefined}
      >
        {Icon && <Icon aria-hidden="true" />}
        <span className="min-w-0 truncate">{label}</span>
      </PageLink>
    </DropdownMenuItem>
  )
}
