import { useContext, useEffect, useId, useState } from "react"
import {
  Check,
  Monitor,
  Moon,
  RotateCcw,
  Search,
  Settings2,
  Sun,
} from "lucide-react"

import { AdminAppearanceContext } from "./admin-appearance-context"
import type { NavigationSearchGroup } from "@/lib/menu-navigation"
import { navigateToPage } from "@/lib/page-location"
import { cn } from "@/lib/utils"
import { useTheme } from "@/providers/theme-provider"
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
  { value: "system", label: "跟随系统", icon: Monitor },
  { value: "light", label: "浅色", icon: Sun },
  { value: "dark", label: "深色", icon: Moon },
] as const

const layouts = [
  { value: "side", label: "展开侧栏" },
  { value: "compact", label: "图标侧栏" },
  { value: "full", label: "全宽" },
  { value: "top", label: "顶部导航" },
] as const

const sidebarStyles = [
  { value: "inset", label: "内嵌" },
  { value: "floating", label: "悬浮" },
  { value: "sidebar", label: "标准" },
] as const

const sidebarPositions = [
  { value: "left", label: "居左" },
  { value: "right", label: "居右" },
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

export function AppearanceSettings() {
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
          <Settings2 aria-hidden="true" />
        </Button>
      </SheetTrigger>
      <SheetContent
        className="gap-0"
        style={{ width: "min(100vw, 29rem)", maxWidth: "none" }}
        overlayClassName="bg-black/40 supports-backdrop-filter:backdrop-blur-none"
        closeLabel="关闭布局设置"
      >
        <SheetHeader className="border-b px-5 py-5 pr-12">
          <SheetTitle className="text-lg font-semibold">布局设置</SheetTitle>
          <SheetDescription>选择后立即应用到后台框架。</SheetDescription>
        </SheetHeader>
        <LayoutControls />
      </SheetContent>
    </Sheet>
  )
}

function LayoutControls() {
  const { theme, setTheme } = useTheme()
  const appearance = useContext(AdminAppearanceContext)
  if (!appearance) throw new Error("LayoutControls must be within AdminLayout")
  const { layout, onLayout, variant, onVariant, sidebarSide, onSidebarSide } = appearance
  return (
    <>
      <div className="grid min-h-0 flex-1 content-start gap-6 overflow-y-auto p-5">
        <AppearanceOptions label="后台主题" options={themes} selected={theme} defaultValue="system" onChange={setTheme} />
        <AppearanceOptions label="侧栏样式" options={sidebarStyles} selected={variant} defaultValue="inset" onChange={onVariant} />
        <AppearanceOptions label="导航布局" options={layouts} selected={layout} defaultValue="side" onChange={onLayout} />
        <AppearanceOptions label="侧栏位置" options={sidebarPositions} selected={sidebarSide} defaultValue="left" onChange={onSidebarSide} />
      </div>
      <SheetFooter className="border-t">
        <Button variant="outline" onClick={() => {
          setTheme("system")
          onVariant("inset")
          onLayout("side")
          onSidebarSide("left")
        }}>
          <RotateCcw aria-hidden="true" /> 恢复全部默认设置
        </Button>
      </SheetFooter>
    </>
  )
}

function AppearanceOptions<T extends string>({
  label,
  options,
  selected,
  defaultValue,
  onChange,
}: {
  label: string
  options: readonly { value: T; label: string }[]
  selected: T
  defaultValue: T
  onChange: (value: T) => void
}) {
  const groupId = useId()
  return (
    <section>
      <div className="mb-2 flex min-h-7 items-center gap-2">
        <h3 id={groupId} className="text-sm font-semibold">{label}</h3>
        {selected !== defaultValue && (
          <Button size="icon-sm" variant="ghost" aria-label={`恢复默认${label}`} title={`恢复默认${label}`} onClick={(event) => {
            const group = event.currentTarget.closest("section")
            onChange(defaultValue)
            group?.querySelector<HTMLInputElement>(`input[value="${defaultValue}"]`)?.focus()
          }}><RotateCcw aria-hidden="true" /></Button>
        )}
      </div>
      <div role="radiogroup" aria-labelledby={groupId} className="grid grid-cols-3 gap-3">
        {options.map(({ value, label: option }) => (
          <label
            key={value}
            className="grid cursor-pointer gap-1.5 text-center text-xs"
          >
            <input
              className="peer sr-only"
              type="radio"
              name={groupId}
              value={value}
              checked={selected === value}
              onChange={() => onChange(value)}
            />
            <span className="relative rounded-md border p-0.5 peer-checked:border-primary peer-focus-visible:ring-2 peer-focus-visible:ring-ring">
              <LayoutPreview value={value} />
              {selected === value && (
                <Check
                  className="absolute top-1 right-1 size-4 rounded-full bg-primary p-0.5 text-primary-foreground"
                  aria-hidden="true"
                />
              )}
            </span>
            {option}
          </label>
        ))}
      </div>
    </section>
  )
}

function LayoutPreview({ value }: { value: string }) {
  const theme = value === "light" || value === "dark" ? value : undefined
  const hasSidebar = value !== "full" && value !== "top"
  const compact = value === "compact"
  return (
    <span
      aria-hidden="true"
      data-workspace-theme={theme}
      className={cn(
        "flex aspect-[8/5] gap-1 rounded-md bg-muted p-1.5 text-foreground",
        value === "right" && "flex-row-reverse",
        value === "sidebar" && "gap-0 overflow-hidden p-0",
        value === "system" && "bg-gradient-to-br from-background to-muted-foreground/30",
      )}
    >
      {hasSidebar && (
        <span className={cn(
          "flex w-1/4 flex-col gap-1 rounded-sm bg-muted-foreground/25 p-1",
          compact && "w-2 px-0.5",
          value === "floating" && "my-1 ml-0.5 rounded-md bg-muted-foreground/50 shadow-xs",
          value === "sidebar" && "rounded-none border-r border-border bg-background",
        )}>
          <span className="h-1 rounded bg-muted-foreground/60" />
          <span className="h-1 rounded bg-muted-foreground/40" />
          <span className="h-1 rounded bg-muted-foreground/40" />
        </span>
      )}
      <span className={cn(
        "grid flex-1 grid-rows-[0.3rem_1fr] gap-1 rounded-sm bg-background p-1",
        value === "inset" && "rounded-md ring-1 ring-border",
        value === "sidebar" && "bg-transparent",
      )}>
        <span className={cn("w-1/2 rounded bg-muted-foreground/60", value === "top" && "w-full")} />
        <span className="grid grid-cols-[2fr_1fr] gap-1">
          <span className="rounded bg-muted" />
          <span className="rounded bg-muted-foreground/25" />
        </span>
      </span>
    </span>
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
