import { useEffect, useState, type ReactNode } from "react"
import { Network, type LucideIcon } from "lucide-react"

import {
  SideNavigationItem,
  TopNavigationItem,
} from "./admin-navigation"
import { AdminProfileMenu } from "./admin-profile-menu"
import {
  AdminAppearanceContext,
  type AdminLayoutMode,
  type AdminSidebarSide,
  type AdminSidebarVariant,
} from "./admin-appearance-context"
import {
  AppearanceSettings,
  NavigationSearch,
  ThemeSwitch,
} from "./admin-tools"
import { PageLink } from "@/components/shared/page-link"
import { Separator } from "@/components/ui/separator"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar"
import { TooltipProvider } from "@/components/ui/tooltip"
import type { Account } from "@/lib/api"
import {
  navigationSearchGroups,
  type NavigationLink,
  type NavigationNode,
} from "@/lib/menu-navigation"
import { cn } from "@/lib/utils"

const layoutKey = "zelior.admin.layout"

type AdminLayoutProps = {
  appName: string
  account: Account
  navigation: NavigationNode[]
  workspace?: NavigationLink
  activeHref: string
  busy: boolean
  onSettings: () => void
  onPassword: () => void
  onLogout: () => void
  children: ReactNode
}

export function AdminLayout(props: AdminLayoutProps) {
  const [layout, setLayout] = useState<AdminLayoutMode>(() => {
    const stored = localStorage.getItem(layoutKey)
    return stored === "compact" || stored === "full" || stored === "top"
      ? stored
      : "side"
  })
  const [variant, setVariant] = useState<AdminSidebarVariant>(() => {
    const stored = localStorage.getItem("zelior.admin.sidebar")
    return stored === "floating" || stored === "sidebar" ? stored : "inset"
  })
  const [sidebarSide, setSidebarSide] = useState<AdminSidebarSide>(() =>
    localStorage.getItem("zelior.admin.sidebar_side") === "right" ? "right" : "left"
  )
  const [collapseMode, setCollapseMode] = useState<"compact" | "full">(() =>
    layout === "full" ? "full" : "compact"
  )

  function updateLayout(next: AdminLayoutMode) {
    if (next === "compact" || next === "full") setCollapseMode(next)
    localStorage.setItem(layoutKey, next)
    setLayout(next)
  }
  function updateVariant(next: AdminSidebarVariant) {
    localStorage.setItem("zelior.admin.sidebar", next)
    setVariant(next)
  }
  function updateSidebarSide(next: AdminSidebarSide) {
    localStorage.setItem("zelior.admin.sidebar_side", next)
    setSidebarSide(next)
  }

  return (
    <TooltipProvider delayDuration={150}>
      <SidebarProvider
        open={layout === "side" || layout === "top"}
        onOpenChange={(open) => {
          if (layout !== "top") updateLayout(open ? "side" : collapseMode)
        }}
      >
        <AdminAppearanceContext.Provider value={{
          layout, variant, sidebarSide, onLayout: updateLayout, onVariant: updateVariant, onSidebarSide: updateSidebarSide,
        }}>
          <AdminFrame {...props} layout={layout} variant={variant} sidebarSide={sidebarSide} collapseMode={collapseMode} />
        </AdminAppearanceContext.Provider>
      </SidebarProvider>
    </TooltipProvider>
  )
}

function AdminFrame({
  appName,
  account,
  navigation,
  workspace,
  activeHref,
  busy,
  onSettings,
  onPassword,
  onLogout,
  layout,
  variant,
  sidebarSide,
  collapseMode,
  children,
}: AdminLayoutProps & {
  layout: AdminLayoutMode
  variant: AdminSidebarVariant
  sidebarSide: AdminSidebarSide
  collapseMode: "compact" | "full"
}) {
  const { isMobile, setOpenMobile, state } = useSidebar()
  const [scrolled, setScrolled] = useState(() => window.scrollY > 10)
  const top = layout === "top" && !isMobile
  const profile = { account, busy, onSettings, onPassword, onLogout }
  const compact =
    !isMobile && state === "collapsed" && collapseMode === "compact"
  const navigationGroups = navigationSearchGroups(navigation)
  const sidebarGroups = sidebarNavigationGroups(navigation, compact)
  if (workspace) {
    const general = {
      id: workspace.id,
      label: "常规",
      items: [workspace],
    }
    navigationGroups.unshift(general)
    sidebarGroups.unshift(general)
  }

  useEffect(() => {
    let previous: boolean | undefined
    function syncHeader() {
      const next = window.scrollY > 10
      if (next === previous) return
      previous = next
      setScrolled(next)
    }
    syncHeader()
    window.addEventListener("scroll", syncHeader, { passive: true })
    return () => window.removeEventListener("scroll", syncHeader)
  }, [])

  return (
    <>
      <a
        href="#admin-content"
        className="sr-only z-[60] rounded-md bg-background px-4 py-2 text-sm focus:not-sr-only focus:fixed focus:top-3 focus:left-3"
        onClick={(event) => {
          event.preventDefault()
          document.getElementById("admin-content")?.focus()
        }}
      >
        跳到主内容
      </a>
      {!top && (
        <Sidebar
          side={sidebarSide}
          variant={variant}
          collapsible={collapseMode === "full" ? "offcanvas" : "icon"}
        >
          <SidebarHeader>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton asChild size="lg" tooltip={appName}>
                  <PageLink
                    href={workspace?.href}
                    aria-label={appName}
                    onClick={() => setOpenMobile(false)}
                  >
                    <BrandIcon />
                    <span className="grid min-w-0 flex-1 text-left text-sm leading-tight group-data-[collapsible=icon]:sr-only">
                      <span className="truncate font-semibold">{appName}</span>
                      <span className="truncate text-xs">管理后台</span>
                    </span>
                  </PageLink>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarHeader>
          <SidebarContent>
            <nav
              aria-label="后台导航"
              className={cn("flex flex-col", !compact && "gap-2")}
            >
              {sidebarGroups.map(
                ({ id, label, icon: Icon, iconColor, items }) => (
                  <SidebarGroup key={id}>
                    {label && (
                      <SidebarGroupLabel asChild>
                        <h2>
                          {Icon && (
                            <Icon
                              className="mr-2"
                              style={{ color: iconColor }}
                              aria-hidden="true"
                            />
                          )}
                          <span className="truncate">{label}</span>
                        </h2>
                      </SidebarGroupLabel>
                    )}
                    <SidebarMenu className="gap-1">
                      {items.map((node) => (
                        <SideNavigationItem
                          key={node.id}
                          node={node}
                          activeHref={activeHref}
                          compact={compact}
                          onNavigate={() => setOpenMobile(false)}
                        />
                      ))}
                    </SidebarMenu>
                  </SidebarGroup>
                )
              )}
            </nav>
          </SidebarContent>
          <SidebarFooter>
            <SidebarMenu>
              <SidebarMenuItem>
                <AdminProfileMenu {...profile} placement="sidebar" />
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarFooter>
          <SidebarRail aria-label="切换侧栏" title="切换侧栏" />
        </Sidebar>
      )}
      <SidebarInset className="@container/content min-w-0">
        <header
          className={cn(
            "sticky top-0 z-30 rounded-t-[inherit]",
            scrolled
              ? "bg-background/95 shadow-sm supports-backdrop-filter:bg-background/20 supports-backdrop-filter:backdrop-blur-lg"
              : "bg-background"
          )}
        >
          <div className="flex h-16 items-center gap-2 px-4 sm:gap-3">
            {top ? (
              <>
                <PageLink
                  href={workspace?.href}
                  className="flex shrink-0 items-center gap-2 rounded-md font-semibold focus-visible:outline-2 focus-visible:outline-ring"
                >
                  <BrandIcon />
                  {appName}
                </PageLink>
                <Separator
                  orientation="vertical"
                  className="mx-1 data-vertical:h-5 data-vertical:self-center"
                />
                <nav
                  aria-label="后台导航"
                  className="flex min-w-0 gap-1 overflow-x-auto"
                >
                  {workspace && (
                    <TopNavigationItem
                      node={workspace}
                      activeHref={activeHref}
                    />
                  )}
                  {navigation.map((node) => (
                    <TopNavigationItem
                      key={node.id}
                      node={node}
                      activeHref={activeHref}
                    />
                  ))}
                </nav>
              </>
            ) : (
              <>
                <SidebarTrigger variant="outline" aria-label="切换侧栏" />
                <Separator
                  orientation="vertical"
                  className="sm:mx-1 data-vertical:h-5 data-vertical:self-center"
                />
              </>
            )}
            {navigationGroups.length > 0 && (
              <NavigationSearch groups={navigationGroups} />
            )}
            <div className="ml-auto flex shrink-0 items-center gap-1 sm:gap-4">
              <ThemeSwitch />
              <AppearanceSettings />
              <AdminProfileMenu {...profile} placement="header" />
            </div>
          </div>
        </header>
        <div
          id="admin-content"
          tabIndex={-1}
          className="mx-auto flex w-full max-w-7xl min-w-0 flex-1 flex-col gap-4 px-4 py-6 outline-none sm:gap-6"
        >
          {children}
        </div>
      </SidebarInset>
    </>
  )
}

function sidebarNavigationGroups(
  navigation: NavigationNode[],
  compact: boolean
) {
  const groups: {
    id: string
    label?: string
    icon?: LucideIcon
    iconColor?: string
    items: NavigationNode[]
  }[] = []
  for (const node of navigation) {
    if (!compact && "children" in node) {
      groups.push({
        id: node.id,
        label: node.label,
        icon: node.icon,
        iconColor: node.iconColor,
        items: node.children,
      })
    } else {
      const preceding = groups.at(-1)
      if (preceding && !preceding.label) preceding.items.push(node)
      else groups.push({ id: node.id, items: [node] })
    }
  }
  return groups
}

function BrandIcon() {
  return (
    <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-sidebar-primary text-sidebar-primary-foreground">
      <Network className="size-4" aria-hidden="true" />
    </span>
  )
}
