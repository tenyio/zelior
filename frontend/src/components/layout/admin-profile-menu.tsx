import { themeHref } from "@/lib/themes"
import { NameAvatar } from "@/components/shared/name-avatar"
import { PageLink } from "@/components/shared/page-link"
import {
  LayoutDashboard,
  ChevronsUpDown,
  Monitor,
  Palette,
  ShieldCheck,
  Settings2,
  LogOut,
  UserRoundCog,
} from "lucide-react"
import { useContext } from "react"

import { AdminAppearanceContext } from "./admin-appearance-context"
import { themes } from "@/components/shared/theme-switch"
import { useTheme } from "@/providers/theme-provider"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { SidebarMenuButton, useSidebar } from "@/components/ui/sidebar"
import type { Account } from "@/lib/api"

export function AdminProfileMenu({
  account,
  placement,
  isSuperAdmin,
  onAppearance,
  personal,
  consoleHref,
  busy,
  onSettings,
  onLogout,
}: {
  account: Account
  isSuperAdmin: boolean
  onAppearance: () => void
  personal: boolean
  consoleHref?: string
  placement: "header" | "sidebar"
  busy: boolean
  onSettings: () => void
  onLogout: () => void
}) {
  const { theme, setTheme, area, settings } = useTheme()
  const { isMobile, setOpenMobile } = useSidebar()
  const sidebarSide = useContext(AdminAppearanceContext)?.sidebarSide
  const inSidebar = placement === "sidebar"
  const name = account.display_name || account.username
  const subtitle = account.email || "@" + account.username
  const identity = isSuperAdmin ? "超级管理员" : "@" + account.username
  const avatar = <NameAvatar name={name} src={account.avatar} />

  function select(action: () => void) {
    if (inSidebar && isMobile) setOpenMobile(false)
    action()
  }

  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger asChild>
        {inSidebar ? (
          <SidebarMenuButton
            size="lg"
            aria-label={`${name}的账户菜单`}
            tooltip="账户菜单"
            className="h-11 data-open:bg-sidebar-accent data-open:text-sidebar-accent-foreground [&>[data-slot=avatar]]:size-6 group-data-[collapsible=icon]:[&>[data-slot=avatar]]:size-8"
            disabled={busy}
          >
            {avatar}
            <div className="grid min-w-0 flex-1 text-left leading-tight group-data-[collapsible=icon]:hidden">
              <span className="truncate text-[13px] font-medium">{name}</span>
              <span
                className="truncate text-xs text-muted-foreground"
                title={identity}
              >
                {identity}
              </span>
            </div>
            <ChevronsUpDown
              className="ml-auto text-muted-foreground group-data-[collapsible=icon]:hidden"
              aria-hidden="true"
            />
          </SidebarMenuButton>
        ) : (
          <Button
            variant="ghost"
            size="icon"
            className="rounded-full p-0"
            aria-label={`${name}的账户菜单`}
            disabled={busy}
          >
            {avatar}
          </Button>
        )}
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align={inSidebar && sidebarSide !== "right" ? "start" : "end"}
        side={inSidebar ? "top" : "bottom"}
        className="w-[15.5rem]"
      >
        <DropdownMenuLabel className="grid gap-2 px-2 py-2 font-normal">
          <div className="flex min-w-0 items-center gap-2.5">
            {avatar}
            <div className="grid min-w-0">
              <span className="truncate text-sm font-semibold text-foreground">
                {name}
              </span>
              <span className="truncate text-xs" title={subtitle}>
                {subtitle}
              </span>
            </div>
          </div>
          {isSuperAdmin && (
            <span className="inline-flex items-center gap-1 justify-self-start rounded-md bg-muted px-1.5 py-0.5 text-[11px] text-foreground">
              <ShieldCheck className="size-3" aria-hidden="true" />
              超级管理员
            </span>
          )}
        </DropdownMenuLabel>
        {(!personal || consoleHref) && <DropdownMenuSeparator />}
        {personal ? (
          consoleHref && (
            <DropdownMenuItem asChild onSelect={() => setOpenMobile(false)}>
              <PageLink href={consoleHref}>
                <LayoutDashboard aria-hidden="true" />
                返回控制台
              </PageLink>
            </DropdownMenuItem>
          )
        ) : (
          <DropdownMenuItem onSelect={() => select(onSettings)}>
            <UserRoundCog aria-hidden="true" />
            个人中心
          </DropdownMenuItem>
        )}
        {inSidebar && consoleHref && (
          <>
            <DropdownMenuSeparator />
            {settings[area].allow_appearance && (
              <div className="flex items-center justify-between gap-2 px-2.5 py-1">
                <span className="flex items-center gap-2.5 text-sm">
                  <Monitor
                    className="size-4 text-muted-foreground"
                    aria-hidden="true"
                  />{" "}
                  外观
                </span>
                <DropdownMenuRadioGroup
                  aria-label="外观"
                  value={theme}
                  className="flex rounded-md bg-muted p-0.5"
                >
                  {themes.map(({ value, label, icon: Icon }) => (
                    <DropdownMenuRadioItem
                      key={value}
                      value={value}
                      aria-label={label}
                      title={label}
                      textValue={label}
                      className="size-7 min-h-0 justify-center rounded p-0 text-muted-foreground focus-visible:ring-2 focus-visible:ring-ring data-[state=checked]:bg-background data-[state=checked]:text-foreground data-[state=checked]:shadow-sm [&>span]:hidden"
                      onSelect={(event) => {
                        event.preventDefault()
                        setTheme(value)
                      }}
                    >
                      <Icon aria-hidden="true" />
                    </DropdownMenuRadioItem>
                  ))}
                </DropdownMenuRadioGroup>
              </div>
            )}
            <DropdownMenuItem onSelect={() => select(onAppearance)}>
              <Settings2 aria-hidden="true" /> 布局设置
            </DropdownMenuItem>
          </>
        )}
        {isSuperAdmin && (
          <DropdownMenuItem asChild onSelect={() => setOpenMobile(false)}>
            <PageLink href={themeHref}>
              <Palette aria-hidden="true" />
              控制台主题
            </PageLink>
          </DropdownMenuItem>
        )}
        <DropdownMenuSeparator />
        <DropdownMenuItem
          variant="destructive"
          onSelect={() => select(onLogout)}
        >
          <LogOut aria-hidden="true" />
          退出登录
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
