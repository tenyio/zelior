import { useEffect, useState } from "react"
import {
  Check,
  Columns2,
  Monitor,
  Moon,
  PanelLeft,
  PanelLeftClose,
  PanelTop,
  Search,
  SlidersHorizontal,
  RectangleHorizontal,
  PanelLeftDashed,
  Sun,
} from "lucide-react"

import type {
  AdminLayoutMode,
  AdminSidebarVariant,
} from "@/components/admin-layout"
import type { NavigationSearchGroup } from "@/lib/menu-navigation"
import { navigateToPage } from "@/lib/page-location"
import { useTheme } from "@/components/theme-provider"
import { Button } from "@/components/ui/button"
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet"

const themes = [
  { value: "light", label: "浅色", icon: Sun },
  { value: "dark", label: "深色", icon: Moon },
  { value: "system", label: "跟随系统", icon: Monitor },
] as const

const layouts = [
  { value: "side", label: "展开侧栏", icon: PanelLeft },
  { value: "compact", label: "图标侧栏", icon: Columns2 },
  { value: "full", label: "全宽", icon: PanelLeftClose },
  { value: "top", label: "顶部导航", icon: PanelTop },
] as const

const sidebarStyles = [
  { value: "inset", label: "内嵌", icon: RectangleHorizontal },
  { value: "floating", label: "悬浮", icon: PanelLeftDashed },
  { value: "sidebar", label: "标准", icon: PanelLeft },
] as const

export function ThemeSwitch() {
  const { theme, setTheme } = useTheme()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="rounded-full"
          aria-label="切换主题"
          title="切换主题"
        >
          <Sun className="dark:hidden" aria-hidden="true" />
          <Moon className="hidden dark:block" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuRadioGroup value={theme}>
          {themes.map(({ value, label, icon: Icon }) => (
            <DropdownMenuRadioItem
              key={value}
              value={value}
              onSelect={() => setTheme(value)}
            >
              <Icon aria-hidden="true" />
              {label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function AppearanceSettings({
  layout,
  onLayout,
  variant,
  onVariant,
}: {
  layout: AdminLayoutMode
  onLayout: (mode: AdminLayoutMode) => void
  variant: AdminSidebarVariant
  onVariant: (variant: AdminSidebarVariant) => void
}) {
  const { theme, setTheme } = useTheme()
  return (
    <Sheet>
      <SheetTrigger asChild>
        <Button
          variant="ghost"
          size="icon"
          className="rounded-full"
          aria-label="布局设置"
          title="布局设置"
        >
          <SlidersHorizontal aria-hidden="true" />
        </Button>
      </SheetTrigger>
      <SheetContent className="gap-0">
        <SheetHeader className="border-b px-5 py-4 pr-12">
          <SheetTitle>布局设置</SheetTitle>
          <SheetDescription>选择桌面端的后台导航布局。</SheetDescription>
        </SheetHeader>
        <div className="grid gap-6 overflow-y-auto p-5">
          <AppearanceOptions
            label="主题"
            options={themes}
            selected={theme}
            onChange={setTheme}
          />
          <AppearanceOptions
            label="侧栏样式"
            options={sidebarStyles}
            selected={variant}
            onChange={onVariant}
          />
          <AppearanceOptions
            label="导航布局"
            options={layouts}
            selected={layout}
            onChange={onLayout}
          />
        </div>
        <SheetFooter className="border-t">
          <Button
            variant="outline"
            onClick={() => {
              setTheme("system")
              onVariant("inset")
              onLayout("side")
            }}
          >
            恢复默认
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  )
}

function AppearanceOptions<T extends string>({
  label,
  options,
  selected,
  onChange,
}: {
  label: string
  options: readonly { value: T; label: string; icon: typeof Sun }[]
  selected: T
  onChange: (value: T) => void
}) {
  return (
    <fieldset>
      <legend className="mb-2 text-sm font-semibold text-muted-foreground">
        {label}
      </legend>
      <div className="grid grid-cols-3 gap-3">
        {options.map(({ value, label: option, icon: Icon }) => (
          <label
            key={value}
            className="grid cursor-pointer gap-1.5 text-center text-xs"
          >
            <input
              className="peer sr-only"
              type="radio"
              name={label}
              checked={selected === value}
              onChange={() => onChange(value)}
            />
            <span className="relative grid h-14 place-items-center rounded-md border bg-muted/30 text-muted-foreground peer-checked:border-primary peer-checked:text-primary peer-focus-visible:ring-2 peer-focus-visible:ring-ring hover:bg-muted">
              <Icon className="size-6" aria-hidden="true" />
              {selected === value && (
                <Check
                  className="absolute top-1 right-1 size-3"
                  aria-hidden="true"
                />
              )}
            </span>
            {option}
          </label>
        ))}
      </div>
    </fieldset>
  )
}

export function NavigationSearch({
  groups,
}: {
  groups: NavigationSearchGroup[]
}) {
  const [open, setOpen] = useState(false)
  const shortcut = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘ K" : "Ctrl K"
  useEffect(() => {
    function handleShortcut(event: KeyboardEvent) {
      if (
        !event.repeat &&
        (event.ctrlKey || event.metaKey) &&
        event.key.toLowerCase() === "k" &&
        (!document.querySelector(
          '[data-state="open"]:is([data-slot="dialog-content"], [data-slot="alert-dialog-content"], [data-slot="sheet-content"])'
        ) ||
          open)
      ) {
        event.preventDefault()
        setOpen(!open)
      }
    }
    window.addEventListener("keydown", handleShortcut)
    return () => window.removeEventListener("keydown", handleShortcut)
  }, [open])

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button
          variant="outline"
          className="h-8 min-w-8 gap-2 rounded-md bg-muted/25 px-2 font-normal text-muted-foreground shadow-none sm:w-40 sm:justify-start lg:w-52 xl:w-64"
          aria-label="搜索页面"
          title="搜索页面"
        >
          <Search className="text-muted-foreground" aria-hidden="true" />
          <span className="hidden sm:inline">搜索页面</span>
          <kbd className="ml-auto hidden rounded border bg-muted px-1.5 font-mono text-[10px] font-medium sm:inline">
            {shortcut}
          </kbd>
        </Button>
      </DialogTrigger>
      <DialogContent
        className="top-[25%] translate-y-0 overflow-hidden p-0 sm:max-w-md"
        showCloseButton={false}
      >
        <DialogHeader className="sr-only">
          <DialogTitle>搜索页面</DialogTitle>
          <DialogDescription>搜索并打开后台页面。</DialogDescription>
        </DialogHeader>
        <Command>
          <CommandInput placeholder="输入页面名称…" aria-label="页面名称" />
          <CommandList>
            <CommandEmpty>找不到匹配的页面。</CommandEmpty>
            {groups.map(({ id, label: groupLabel, items }) => (
              <CommandGroup key={id ?? "root"} heading={groupLabel}>
                {items.map(
                  ({ id, href, label, icon: Icon, iconColor, newWindow }) => (
                    <CommandItem
                      key={id}
                      value={id}
                      keywords={
                        groupLabel ? [label, href, groupLabel] : [label, href]
                      }
                      onSelect={() => {
                        if (newWindow)
                          window.open(href, "_blank", "noopener,noreferrer")
                        else navigateToPage(href)
                        setOpen(false)
                      }}
                    >
                      {Icon && (
                        <Icon style={{ color: iconColor }} aria-hidden="true" />
                      )}
                      {label}
                    </CommandItem>
                  )
                )}
              </CommandGroup>
            ))}
          </CommandList>
        </Command>
      </DialogContent>
    </Dialog>
  )
}
