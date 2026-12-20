import { useRef, useState, type ReactNode } from "react"
import {
  Bell,
  ArrowLeft,
  ArrowDown,
  ArrowUp,
  Check,
  CirclePlus,
  Copy,
  Paperclip,
  Gauge,
  GripVertical,
  LayoutGrid,
  Monitor,
  Plus,
  RotateCcw,
  Save,
  Server,
  Settings2,
  Shield,
  Smartphone,
  Tablet,
  Users,
  X,
  Logs,
  MoveDiagonal2,
} from "lucide-react"
import { PageHeader, HeaderButton } from "@/components/shared/page-header"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
  DialogClose,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  DropdownMenuChevron,
} from "@/components/ui/dropdown-menu"
import { cn } from "@/lib/utils"
import type { NavigationLink } from "@/lib/menu-navigation"
import {
  widgetInfo,
  defaultLayout,
  moveWidget,
  type WidgetID,
  type Widget,
  devices as deviceKeys,
  type Device,
  type WorkspacePreferences,
} from "./workspace-layout"

const icons = {
  users: Users,
  attachments: Paperclip,
  roles: Shield,
  logs: Logs,
  shortcuts: LayoutGrid,
  activity: Bell,
  monitor: Server,
}
const devices = {
  desktop: { name: "桌面端", icon: Monitor },
  tablet: { name: "平板端", icon: Tablet },
  mobile: { name: "手机端", icon: Smartphone },
}
type ChangeRows = (next: Widget[]) => void

export function WorkspaceToolbar({
  mobile,
  device,
  onDevice,
  dirty,
  allowed,
  draft,
  onBack,
  onSave,
  onChange,
}: {
  mobile: boolean
  device: Device
  onDevice: (device: Device) => void
  dirty: boolean
  allowed: WidgetID[]
  draft: WorkspacePreferences
  onBack: () => void
  onSave: () => void
  onChange: ChangeRows
}) {
  const [open, setOpen] = useState(false)
  const [category, setCategory] = useState("全部")
  const sources = deviceKeys.filter((key) => key !== device)
  const rows = draft[device]
  return (
    <div className="grid gap-2">
      <PageHeader
        title={
          <>
            <Gauge className="@max-xs/page:hidden" />
            编辑工作台
          </>
        }
        description={mobile ? "手机端" : undefined}
      >
        {!mobile && (
          <div className="flex rounded-lg bg-muted p-1 @max-3xl/page:hidden">
            {deviceKeys.map((key) => {
              const { icon: Icon, name } = devices[key]
              return (
                <Button
                  key={key}
                  variant="ghost"
                  size="sm"
                  aria-pressed={device === key}
                  className="text-muted-foreground aria-pressed:bg-background aria-pressed:text-foreground aria-pressed:shadow-xs"
                  onClick={() => onDevice(key)}
                >
                  <Icon />
                  {name}
                </Button>
              )
            })}
          </div>
        )}
        <HeaderButton
          onClick={onBack}
          title="返回"
          className="@max-lg/page:size-9 @max-lg/page:p-0"
        >
          <ArrowLeft />
          <span className="@max-lg/page:sr-only">返回</span>
        </HeaderButton>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <HeaderButton
              title="添加部件"
              className="@max-lg/page:size-9 @max-lg/page:p-0"
            >
              <CirclePlus />
              <span className="@max-lg/page:sr-only">添加部件</span>
              <span className="@max-lg/page:hidden">
                <DropdownMenuChevron />
              </span>
            </HeaderButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem
              onSelect={() => {
                setCategory("全部")
                setOpen(true)
              }}
            >
              <LayoutGrid />
              小部件中心
            </DropdownMenuItem>
            {sources.map((other) => (
              <DropdownMenuItem
                key={other}
                onSelect={() =>
                  onChange(
                    draft[other].map(({ id, hidden, limit }) => ({
                      id,
                      hidden,
                      limit,
                    }))
                  )
                }
              >
                <Copy />从{devices[other].name}复制
              </DropdownMenuItem>
            ))}
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onSelect={() =>
                onChange(
                  defaultLayout().filter((row) => allowed.includes(row.id))
                )
              }
            >
              <RotateCcw />
              恢复默认布局
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <HeaderButton variant="default" onClick={onSave} disabled={!dirty}>
          <Save />
          保存
        </HeaderButton>
      </PageHeader>
      {!mobile && (
        <div className="flex w-fit rounded-lg bg-muted p-1 @3xl/workspace:hidden">
          {deviceKeys.map((key) => (
            <Button
              key={key}
              variant="ghost"
              size="sm"
              aria-pressed={device === key}
              className="aria-pressed:bg-card aria-pressed:shadow-xs"
              onClick={() => onDevice(key)}
            >
              {devices[key].name}
            </Button>
          ))}
        </div>
      )}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          className="max-h-[85dvh] overflow-y-auto sm:max-w-xl"
          aria-describedby={undefined}
        >
          <DialogHeader>
            <DialogTitle>小部件中心</DialogTitle>
          </DialogHeader>
          <div className="flex gap-1">
            {[
              "全部",
              ...new Set(allowed.map((id) => widgetInfo[id].category)),
            ].map((name) => (
              <Button
                key={name}
                variant={category === name ? "secondary" : "ghost"}
                size="sm"
                aria-pressed={category === name}
                onClick={() => setCategory(name)}
              >
                {name}
              </Button>
            ))}
          </div>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {allowed
              .filter(
                (id) =>
                  category === "全部" || widgetInfo[id].category === category
              )
              .map((id) => {
                const Icon = icons[id]
                const added = rows.some((item) => item.id === id)
                return (
                  <button
                    key={id}
                    disabled={added}
                    className="group grid overflow-hidden rounded-xl border text-sm transition-colors enabled:hover:border-primary disabled:text-muted-foreground"
                    onClick={() => {
                      onChange([...rows, { id }])
                      setOpen(false)
                    }}
                  >
                    <span className="grid h-20 place-items-center bg-muted/50 group-enabled:group-hover:bg-primary/10">
                      <Icon className="size-7" strokeWidth={1.5} />
                    </span>
                    <span className="flex items-center justify-between gap-1 p-3">
                      {widgetInfo[id].label}
                      {added ? (
                        <>
                          <Check className="size-4" />
                          <span className="sr-only">已添加</span>
                        </>
                      ) : (
                        <Plus className="size-4" />
                      )}
                    </span>
                  </button>
                )
              })}
          </div>
        </DialogContent>
      </Dialog>
    </div>
  )
}

const widths: Record<number, string> = {
  0: "自动",
  2: "1/3",
  3: "1/2",
  4: "2/3",
  6: "整行",
}

export function EditableWidget({
  item,
  rows,
  visible,
  modules,
  span,
  mobile,
  onChange,
  children,
}: {
  item: Widget
  rows: Widget[]
  visible: Widget[]
  modules: NavigationLink[]
  span: number
  mobile: boolean
  onChange: ChangeRows
  children: ReactNode
}) {
  const [open, setOpen] = useState(false)
  const resize = useRef<{
    x: number
    y: number
    step: number
    span: number
    initial: Widget
    height: number
  } | null>(null)
  const content = useRef<HTMLDivElement>(null)
  const target = useRef<HTMLElement | null>(null)
  const label = widgetInfo[item.id].label
  const index = visible.indexOf(item)
  const sizes = mobile ? [3, 6] : [2, 3, 4, 6]
  function patch(fields: Partial<Widget>) {
    onChange(
      rows.map((row) => (row.id === item.id ? { ...row, ...fields } : row))
    )
  }
  function move(offset: number) {
    const neighbor = visible[index + offset]
    if (neighbor) onChange(moveWidget(rows, item.id, neighbor.id))
  }
  function clearTarget() {
    target.current?.removeAttribute("data-drop")
    target.current = null
  }
  return (
    <>
      <div className="mb-1 flex justify-end gap-0.5 text-muted-foreground">
        <Button
          size="icon"
          variant="ghost"
          title="拖动排序，或使用方向键移动"
          aria-label={"移动" + label}
          className="mr-auto cursor-grab touch-none active:cursor-grabbing"
          onKeyDown={(e) => {
            if (
              ["ArrowLeft", "ArrowUp", "ArrowRight", "ArrowDown"].includes(
                e.key
              )
            ) {
              e.preventDefault()
              move(e.key === "ArrowUp" || e.key === "ArrowLeft" ? -1 : 1)
            }
          }}
          onPointerDown={(e) => {
            if (e.button === 0) e.currentTarget.setPointerCapture(e.pointerId)
          }}
          onPointerMove={(e) => {
            if (!e.currentTarget.hasPointerCapture(e.pointerId)) return
            const next = document
              .elementFromPoint(e.clientX, e.clientY)
              ?.closest<HTMLElement>("[data-widget]")
            clearTarget()
            if (next && next.dataset.widget !== item.id) {
              target.current = next
              next.setAttribute("data-drop", "")
            }
          }}
          onPointerUp={() => {
            const to = visible.find(
              (row) => row.id === target.current?.dataset.widget
            )
            clearTarget()
            if (to) onChange(moveWidget(rows, item.id, to.id))
          }}
          onLostPointerCapture={clearTarget}
        >
          <GripVertical />
        </Button>
        <Button
          size="icon"
          variant="ghost"
          aria-label={"配置" + label}
          title="部件配置"
          onClick={() => setOpen(true)}
        >
          <Settings2 />
        </Button>
        <Button
          size="icon"
          variant="ghost"
          aria-label={"移除" + label}
          title="移除"
          className="hover:text-destructive"
          onClick={() => onChange(rows.filter((row) => row.id !== item.id))}
        >
          <X />
        </Button>
      </div>
      <div
        className={cn(
          "relative grid min-w-0 grid-cols-1",
          !item.height && "grow"
        )}
      >
        <div
          ref={content}
          inert
          className="overflow-auto rounded-xl"
          style={{ height: item.height }}
        >
          {children}
        </div>
        <span
          aria-hidden="true"
          title="拖动调整大小"
          className="absolute -right-1.5 -bottom-1.5 grid size-6 cursor-nwse-resize touch-none place-items-center text-muted-foreground hover:text-foreground"
          onPointerDown={(e) => {
            const box = content.current
            const grid = box?.closest("[data-widget]")?.parentElement
            if (e.button !== 0 || !box || !grid) return
            e.currentTarget.setPointerCapture(e.pointerId)
            resize.current = {
              x: e.clientX,
              y: e.clientY,
              span,
              step:
                (grid.clientWidth +
                  parseFloat(getComputedStyle(grid).columnGap)) /
                6,
              height: box.offsetHeight,
              initial: item,
            }
          }}
          onPointerMove={(e) => {
            const start = resize.current
            if (!start || !e.currentTarget.hasPointerCapture(e.pointerId))
              return
            const desired = start.span + (e.clientX - start.x) / start.step
            const width = sizes.reduce((a, b) =>
              Math.abs(a - desired) < Math.abs(b - desired) ? a : b
            )
            const dy = e.clientY - start.y
            patch({
              span:
                Math.abs(e.clientX - start.x) < 5 || width === start.span
                  ? start.initial.span
                  : width,
              height:
                Math.abs(dy) > 5
                  ? Math.max(96, Math.min(720, Math.round(start.height + dy)))
                  : start.initial.height,
            })
          }}
          onLostPointerCapture={() => {
            resize.current = null
          }}
        >
          <MoveDiagonal2 className="size-4 rounded-full bg-card p-0.5 ring-1 ring-border" />
        </span>
      </div>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          className="max-h-[85dvh] overflow-y-auto sm:max-w-md"
          aria-describedby={undefined}
        >
          <DialogHeader>
            <DialogTitle>{label} · 部件配置</DialogTitle>
          </DialogHeader>
          <fieldset className="grid gap-2">
            <legend className="mb-2 text-sm font-medium">部件宽度</legend>
            <div className="flex flex-wrap gap-1">
              {[0, ...sizes].map((size) => (
                <Button
                  key={size}
                  size="sm"
                  variant={(item.span ?? 0) === size ? "default" : "outline"}
                  aria-pressed={(item.span ?? 0) === size}
                  onClick={() => patch({ span: size || undefined })}
                >
                  {widths[size]}
                </Button>
              ))}
            </div>
          </fieldset>
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={!index}
              onClick={() => move(-1)}
            >
              <ArrowUp />
              上移
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={index === visible.length - 1}
              onClick={() => move(1)}
            >
              <ArrowDown />
              下移
            </Button>
            {item.height && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => patch({ height: undefined })}
              >
                恢复自动高度
              </Button>
            )}
          </div>
          {item.id === "activity" && (
            <fieldset>
              <legend className="mb-2 text-sm font-medium">显示条数</legend>
              <div className="flex gap-2">
                {[3, 5, 10].map((limit) => (
                  <Button
                    key={limit}
                    size="sm"
                    variant={
                      (item.limit ?? 5) === limit ? "default" : "outline"
                    }
                    aria-pressed={(item.limit ?? 5) === limit}
                    onClick={() => patch({ limit })}
                  >
                    {limit} 条
                  </Button>
                ))}
              </div>
            </fieldset>
          )}
          {item.id === "shortcuts" && modules.length > 0 && (
            <fieldset>
              <legend className="mb-2 text-sm font-medium">显示入口</legend>
              <div className="grid grid-cols-2 gap-2">
                {modules.map(({ id, label }) => (
                  <label
                    key={id}
                    className="flex items-center gap-2 py-1 text-sm"
                  >
                    <input
                      type="checkbox"
                      className="size-4 accent-primary"
                      checked={!item.hidden?.includes(id)}
                      onChange={(e) => {
                        const hidden = item.hidden ?? []
                        patch({
                          hidden: e.target.checked
                            ? hidden.filter((value) => value !== id)
                            : [...hidden, id],
                        })
                      }}
                    />
                    {label}
                  </label>
                ))}
              </div>
            </fieldset>
          )}
          <DialogFooter>
            <DialogClose asChild>
              <Button>完成</Button>
            </DialogClose>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
