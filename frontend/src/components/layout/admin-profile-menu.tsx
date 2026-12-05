import { ChevronsUpDown, KeyRound, LogOut, UserRoundCog } from "lucide-react"
import { useContext } from "react"

import { AdminAppearanceContext } from "./admin-appearance-context"
import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { SidebarMenuButton, useSidebar } from "@/components/ui/sidebar"
import type { Account } from "@/lib/api"
import { cn } from "@/lib/utils"

export function AdminProfileMenu({
  account,
  placement,
  busy,
  onSettings,
  onPassword,
  onLogout,
}: {
  account: Account
  placement: "header" | "sidebar"
  busy: boolean
  onSettings: () => void
  onPassword: () => void
  onLogout: () => void
}) {
  const { isMobile, setOpenMobile } = useSidebar()
  const sidebarSide = useContext(AdminAppearanceContext)?.sidebarSide
  const inSidebar = placement === "sidebar"
  const name = account.display_name || account.username
  const subtitle = account.email || account.username
  const initials = Array.from(name.trim())
    .slice(0, 2)
    .join("")
    .toLocaleUpperCase()

  const avatar = (
    <Avatar
      aria-hidden="true"
      className={cn(inSidebar && "rounded-lg after:rounded-lg")}
    >
      <AvatarFallback
        className={cn(
          "bg-muted text-xs font-semibold text-foreground",
          inSidebar && "rounded-lg"
        )}
      >
        {initials}
      </AvatarFallback>
    </Avatar>
  )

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
            className="data-open:bg-sidebar-accent data-open:text-sidebar-accent-foreground"
            disabled={busy}
          >
            {avatar}
            <div className="grid min-w-0 flex-1 gap-0.5 text-left leading-tight">
              <span className="truncate font-semibold">{name}</span>
              <span className="truncate text-xs text-muted-foreground" title={subtitle}>
                {subtitle}
              </span>
            </div>
            <ChevronsUpDown
              className="ml-auto text-muted-foreground"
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
        align="end"
        side={inSidebar ? (isMobile ? "top" : sidebarSide === "right" ? "left" : "right") : "bottom"}
        sideOffset={6}
        className="w-56"
      >
        <DropdownMenuLabel className="grid gap-1 px-2 py-2 font-normal">
          <span className="truncate text-sm font-semibold text-foreground">
            {name}
          </span>
          <span className="truncate text-xs text-muted-foreground" title={subtitle}>
            {subtitle}
          </span>
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={() => select(onSettings)}>
          <UserRoundCog aria-hidden="true" />
          个人设置
        </DropdownMenuItem>
        <DropdownMenuItem onSelect={() => select(onPassword)}>
          <KeyRound aria-hidden="true" />
          修改密码
        </DropdownMenuItem>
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
