import {
  messagePage,
  personalPages,
  settingsSections,
} from "@/features/settings/settings-navigation"
import { useEffect, useState, type ReactNode } from "react"

import { SideNavigationItem, TopNavigationItem } from "./admin-navigation"
import { AdminProfileMenu } from "./admin-profile-menu"
import {
  AdminAppearanceContext,
  type AdminLayoutMode,
  type AdminSidebarSide,
  type AdminSidebarVariant,
} from "./admin-appearance-context"
import {
  AppearanceSettings,
  AppearanceTrigger,
  NavigationSearch,
} from "./admin-tools"
import { ThemeSwitch } from "@/components/shared/theme-switch"
import { BrandIcon } from "@/components/shared/brand-icon"
import { PageLink } from "@/components/shared/page-link"
import { Separator } from "@/components/ui/separator"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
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
import { systemSettingsHref } from "@/lib/console-menu"
import { themeHref } from "@/lib/themes"
import {
  navigationSearchGroups,
  type NavigationLink,
  type NavigationNode,
} from "@/lib/menu-navigation"
import { cn } from "@/lib/utils"

const layoutKey = "zelior.admin.layout"

type AdminLayoutProps = {
  isSuperAdmin: boolean
  appName: string
  account: Account
  navigation: NavigationNode[]
  workspace?: NavigationLink
  activeHref: string
  busy: boolean
  onSettings: () => void
  onLogout: () => void
  children: ReactNode
}

export function AdminLayout(props: AdminLayoutProps) {
  const [appearanceOpen, setAppearanceOpen] = useState(false)
  const [layout, setLayout] = useState<AdminLayoutMode>(() => {
    const stored = localStorage.getItem(layoutKey)
    return stored === "compact" || stored === "full" || stored === "top"
      ? stored
      : "side"
  })
  const [variant, setVariant] = useState<AdminSidebarVariant>(() => {
    const stored = localStorage.getItem("zelior.admin.sidebar")
    return stored === "floating" || stored === "inset" ? stored : "sidebar"
  })
  const [sidebarSide, setSidebarSide] = useState<AdminSidebarSide>(() =>
    localStorage.getItem("zelior.admin.sidebar_side") === "right"
      ? "right"
      : "left"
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
        <AdminAppearanceContext.Provider
          value={{
            layout,
            variant,
            sidebarSide,
            onLayout: updateLayout,
            onVariant: updateVariant,
            onSidebarSide: updateSidebarSide,
          }}
        >
          <AppearanceSettings
            open={appearanceOpen}
            onOpenChange={setAppearanceOpen}
          >
            <AdminFrame
              {...props}
              onAppearance={() => setAppearanceOpen(true)}
              layout={layout}
              variant={variant}
              sidebarSide={sidebarSide}
              collapseMode={collapseMode}
            />
          </AppearanceSettings>
        </AdminAppearanceContext.Provider>
      </SidebarProvider>
    </TooltipProvider>
  )
}

function AdminFrame({
  isSuperAdmin,
  onAppearance,
  appName,
  account,
  navigation,
  workspace,
  activeHref: routeHref,
  busy,
  onSettings,
  onLogout,
  layout,
  variant,
  sidebarSide,
  collapseMode,
  children,
}: AdminLayoutProps & {
  onAppearance: () => void
  layout: AdminLayoutMode
  variant: AdminSidebarVariant
  sidebarSide: AdminSidebarSide
  collapseMode: "compact" | "full"
}) {
  const { isMobile, setOpenMobile, state } = useSidebar()
  const [scrolled, setScrolled] = useState(() => window.scrollY > 10)
  const top = layout === "top" && !isMobile
  const personal = personalPages.some((section) => section.href === routeHref)
  const showHeader = top || isMobile || layout === "full"
  const profile = {
    isSuperAdmin,
    onAppearance,
    personal,
    consoleHref: workspace?.href,
    account,
    busy,
    onSettings,
    onLogout,
  }
  const compact =
    !isMobile && state === "collapsed" && collapseMode === "compact"
  const pages = personal ? [...personalPages] : navigation
  const home = personal ? undefined : workspace
  const navigationGroups = navigationSearchGroups(pages)
  const settings = navigationGroups
    .flatMap((group) => group.items)
    .find((item) => item.href === systemSettingsHref)
  const activeHref =
    settings && routeHref === "/parameters" ? settings.href : routeHref
  if (settings) {
    navigationGroups.push({
      id: "system-settings",
      label: "系统设置",
      items: [
        { id: "themes", label: "控制台主题", href: themeHref },
        { id: "parameters", label: "参数管理", href: "/parameters" },
      ],
    })
  }
  // Profile and security share one entry. Messages have their own inbox.
  const sidebarItems = personal
    ? [{ ...settingsSections[0], label: "我的" }, messagePage]
    : home
      ? [home, ...pages]
      : pages
  if (home) {
    const general = {
      id: home.id,
      label: "常规",
      items: [home],
    }
    navigationGroups.unshift(general)
  }

  useEffect(() => {
    if (!showHeader) return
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
  }, [showHeader])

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
          mobileTitle={personal ? "个人中心导航" : "后台导航"}
          className={
            compact ? "[&_[data-sidebar=menu-button]]:mx-auto" : undefined
          }
          side={sidebarSide}
          variant={variant}
          collapsible={collapseMode === "full" ? "offcanvas" : "icon"}
        >
          <SidebarHeader>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton
                  asChild
                  size="lg"
                  tooltip="返回首页"
                  className="group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:p-0!"
                >
                  <PageLink
                    href="/"
                    aria-label={appName + "，返回首页"}
                    title="返回首页"
                    onClick={() => setOpenMobile(false)}
                  >
                    <BrandIcon />
                    <span className="grid min-w-0 flex-1 text-left text-sm leading-tight group-data-[collapsible=icon]:sr-only">
                      <span className="truncate font-semibold">{appName}</span>
                      <span className="truncate text-xs">
                        {personal ? "个人中心" : "控制台"}
                      </span>
                    </span>
                  </PageLink>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
            {!showHeader && navigationGroups.length > 0 && (
              <NavigationSearch
                groups={navigationGroups}
                sidebar
                compact={compact}
              />
            )}
          </SidebarHeader>
          <SidebarContent>
            <nav aria-label={personal ? "个人中心导航" : "后台导航"}>
              <SidebarGroup>
                <SidebarMenu className="gap-1">
                  {sidebarItems.map((node) => (
                    <SideNavigationItem
                      key={node.id}
                      storageKey={`zelior.sidebar.closed.${account.id}.${node.id}`}
                      node={node}
                      activeHref={
                        personal && activeHref !== messagePage.href
                          ? settingsSections[0].href
                          : activeHref
                      }
                      compact={compact}
                      onNavigate={() => setOpenMobile(false)}
                    />
                  ))}
                </SidebarMenu>
              </SidebarGroup>
            </nav>
          </SidebarContent>
          <SidebarFooter
            className={cn(
              "items-center gap-1 border-t",
              !compact && "flex-row py-1"
            )}
          >
            <SidebarMenu className="min-w-0 flex-1">
              <SidebarMenuItem>
                <AdminProfileMenu {...profile} placement="sidebar" />
              </SidebarMenuItem>
            </SidebarMenu>
            {!compact && (
              <Separator
                orientation="vertical"
                className="data-vertical:h-5 data-vertical:self-center"
              />
            )}
            <SidebarTrigger
              className="shrink-0 text-muted-foreground"
              aria-label={compact ? "展开侧栏" : "收起侧栏"}
              aria-expanded={!compact}
              title={compact ? "展开侧栏" : "收起侧栏"}
            />
          </SidebarFooter>
          <SidebarRail aria-label="切换侧栏" title="切换侧栏" />
        </Sidebar>
      )}
      <SidebarInset className="@container/content min-w-0 bg-canvas">
        {showHeader && (
          <header
            className={cn(
              "sticky top-0 z-30 rounded-t-[inherit]",
              scrolled
                ? "bg-background/95 shadow-sm supports-backdrop-filter:bg-background/20 supports-backdrop-filter:backdrop-blur-lg"
                : "bg-background"
            )}
          >
            <div
              className={cn(
                "flex items-center gap-2 px-4 sm:gap-3",
                top ? "min-h-16 flex-wrap py-3 xl:flex-nowrap" : "h-14"
              )}
            >
              {top ? (
                <>
                  <PageLink
                    href="/"
                    title="返回首页"
                    aria-label={appName + "，返回首页"}
                    className="flex max-w-[28%] shrink-0 items-center gap-2 rounded-md font-semibold focus-visible:outline-2 focus-visible:outline-ring"
                  >
                    <BrandIcon />
                    <span className="truncate">{appName}</span>
                  </PageLink>
                  <Separator
                    orientation="vertical"
                    className="mx-1 data-vertical:h-5 data-vertical:self-center"
                  />
                  <nav
                    aria-label={personal ? "个人中心导航" : "后台导航"}
                    className="order-last flex w-full min-w-0 gap-1 overflow-x-auto xl:order-none xl:w-auto xl:flex-1"
                  >
                    {home && (
                      <TopNavigationItem node={home} activeHref={activeHref} />
                    )}
                    {pages.map((node) => (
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
                  {isMobile && (
                    <PageLink
                      href="/"
                      aria-label="返回首页"
                      className="shrink-0 rounded-lg focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <BrandIcon />
                    </PageLink>
                  )}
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
                {workspace && <AppearanceTrigger />}
                <AdminProfileMenu {...profile} placement="header" />
              </div>
            </div>
          </header>
        )}
        <div
          id="admin-content"
          tabIndex={-1}
          className={cn(
            "mx-auto flex w-full min-w-0 flex-1 flex-col gap-4 outline-none sm:gap-6",
            !personal && "max-w-7xl px-4 py-6 sm:px-6 lg:px-8"
          )}
        >
          {children}
        </div>
      </SidebarInset>
    </>
  )
}
