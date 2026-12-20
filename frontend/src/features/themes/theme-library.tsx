import { useUnsavedChanges } from "@/components/shared/unsaved-changes"
import { PageHeader, HeaderButton } from "@/components/shared/page-header"
import { ThemeTransfer } from "./theme-transfer"
import { useState } from "react"
import {
  ArrowLeft,
  Download,
  Ellipsis,
  Eye,
  Paintbrush,
  Plus,
  Trash2,
  Upload,
} from "lucide-react"
import { PalettePreview } from "@/components/shared/palette-picker"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuContent,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import {
  themeHref,
  paletteStyle,
  newID,
  modeLabels,
  modes,
  presets,
  validPalette,
  type Palette,
  type ThemeSettings,
  type Mode,
} from "@/lib/themes"

type Action =
  | { kind: "edit" | "create" | "delete"; palette: Palette; original?: Palette }
  | { kind: "preview"; palette: Palette; mode: Mode }

export function ThemeLibrary({
  settings,
  status,
  busy,
  failure,
  save,
}: {
  status: string
  settings: ThemeSettings
  busy: boolean
  failure: string
  save: (next: ThemeSettings) => Promise<boolean>
}) {
  const [action, setAction] = useState<Action>()
  const [error, setError] = useState("")
  const [transfer, setTransfer] = useState<"import" | Palette>()
  const all = [...presets, ...settings.custom]
  const full = settings.custom.length >= 16
  const disabled = busy || !!failure
  const draft = action?.palette
  const dirty =
    (action?.kind === "create" || action?.kind === "edit") &&
    JSON.stringify(action.original) !== JSON.stringify(draft)
  const { prompt, confirmLeave } = useUnsavedChanges(dirty, busy)
  function close() {
    confirmLeave(() => {
      setAction(undefined)
      setError("")
    })
  }
  function create(source?: Palette) {
    setError("")
    const palette = {
      ...(source ?? presets[0]),
      id: newID(),
      name: source ? source.name + " 副本" : "",
    }
    setAction({ kind: "create", palette, original: palette })
  }

  async function submit() {
    if (!action || !draft || action.kind === "preview") return
    let custom = settings.custom
    if (action.kind === "delete")
      custom = custom.filter((p) => p.id !== draft.id)
    else {
      const next = { ...draft, name: draft.name.trim() }
      if (!validPalette(next)) {
        setError("请输入 1 至 32 个字符的主题名称。")
        return
      }
      if (
        all.some(
          (item) =>
            item.id !== next.id &&
            item.name.toLowerCase() === next.name.toLowerCase()
        )
      ) {
        setError("主题名称已存在，请更换名称。")
        return
      }
      custom =
        action.kind === "edit"
          ? custom.map((p) => (p.id === next.id ? next : p))
          : [...custom, next]
    }
    if (await save({ ...settings, custom })) setAction(undefined)
  }

  return (
    <div className="@container grid min-w-0 grid-cols-1 gap-4">
      <PageHeader
        title="控制台主题"
        description={full ? "自定义主题已达 16 个上限" : status}
        actions={[
          { label: "返回", icon: <ArrowLeft />, href: themeHref },
          {
            label: "导入",
            icon: <Upload />,
            disabled: disabled || full,
            onClick: () => setTransfer("import"),
          },
        ]}
      >
        <HeaderButton
          variant="default"
          disabled={disabled || full}
          onClick={() => create()}
        >
          <Plus />
          创建主题
        </HeaderButton>
      </PageHeader>
      {prompt}
      {transfer && (
        <ThemeTransfer
          palette={transfer === "import" ? undefined : transfer}
          onClose={() => setTransfer(undefined)}
          onImport={(palette) => {
            setTransfer(undefined)
            setError("")
            setAction({ kind: "create", palette })
          }}
        />
      )}
      <div className="grid grid-cols-1 gap-4 @xl:grid-cols-2 @4xl:grid-cols-3">
        {all.map((p) => {
          const builtin = presets.includes(p)
          const used = [settings.console, settings.personal].some((policy) =>
            modes.some((m) => policy[m] === p.id)
          )
          return (
            <article
              key={p.id}
              className="surface grid min-w-0 grid-cols-1 gap-4 p-4"
            >
              <header className="flex min-w-0 items-center gap-2">
                <h2 className="truncate text-sm font-semibold" title={p.name}>
                  {p.name}
                </h2>
                {builtin && (
                  <span className="shrink-0 rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">
                    内置
                  </span>
                )}
                {used && (
                  <span className="ml-auto shrink-0 text-xs text-muted-foreground">
                    默认使用中
                  </span>
                )}
              </header>
              <div className="grid grid-cols-2 gap-3">
                {modes.map((mode) => (
                  <button
                    key={mode}
                    type="button"
                    aria-label={"预览 " + p.name + " " + modeLabels[mode]}
                    className="group grid cursor-pointer gap-2 rounded-md text-xs"
                    onClick={() => {
                      setError("")
                      setAction({ kind: "preview", mode, palette: p })
                    }}
                  >
                    <PalettePreview palette={p} mode={mode} />
                    <span className="flex items-center justify-between gap-1">
                      <span>{modeLabels[mode]}</span>
                      <span className="flex items-center gap-1 text-muted-foreground group-hover:text-foreground">
                        <Eye className="size-3" />
                        预览
                      </span>
                    </span>
                  </button>
                ))}
              </div>
              <footer className="flex items-center gap-2 border-t pt-3">
                <Button
                  className="flex-1"
                  variant="outline"
                  size="sm"
                  disabled={disabled || (builtin && full)}
                  onClick={() => {
                    setError("")
                    if (builtin) create(p)
                    else setAction({ kind: "edit", palette: p, original: p })
                  }}
                >
                  <Paintbrush />
                  {builtin ? "自定义" : "编辑"}
                </Button>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="outline"
                      size="icon-sm"
                      aria-label={p.name + " 更多"}
                    >
                      <Ellipsis />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem onSelect={() => setTransfer(p)}>
                      <Download />
                      导出主题
                    </DropdownMenuItem>
                    {!builtin && (
                      <>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                          disabled={disabled || used}
                          variant="destructive"
                          onSelect={() => {
                            setError("")
                            setAction({ kind: "delete", palette: p })
                          }}
                        >
                          <Trash2 />
                          {used ? "请先更换默认主题" : "删除主题"}
                        </DropdownMenuItem>
                      </>
                    )}
                  </DropdownMenuContent>
                </DropdownMenu>
              </footer>
            </article>
          )
        })}
      </div>
      {action && draft && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open) close()
          }}
        >
          <DialogContent className="max-h-[90dvh] overflow-y-auto overscroll-contain sm:max-w-lg">
            {action.kind === "preview" ? (
              <>
                <DialogHeader>
                  <DialogTitle className="pr-6 break-all">
                    {draft.name}
                  </DialogTitle>
                  <DialogDescription>
                    {modeLabels[action.mode]}主题预览
                  </DialogDescription>
                </DialogHeader>
                <div
                  data-workspace-theme={action.mode}
                  style={paletteStyle(draft, action.mode)}
                  className="grid gap-3 rounded-lg border bg-canvas p-4 text-foreground"
                >
                  <div className="flex items-center justify-between">
                    <strong>工作台</strong>
                    <span className="rounded-md bg-primary px-3 py-1.5 text-xs text-primary-foreground">
                      新建
                    </span>
                  </div>
                  <div className="grid grid-cols-2 gap-3">
                    {["用户", "角色"].map((label, i) => (
                      <div
                        key={label}
                        className="rounded-lg border bg-card p-3"
                      >
                        <p className="text-xs text-muted-foreground">{label}</p>
                        <p className="mt-1 text-lg font-semibold">
                          {i === 0 ? 128 : 6}
                        </p>
                      </div>
                    ))}
                  </div>
                  <div className="rounded-lg border bg-card p-3">
                    <p className="mb-3 font-medium">快捷入口</p>
                    <div className="flex flex-wrap gap-2 text-xs">
                      {["用户管理", "角色管理", "参数管理"].map((item) => (
                        <span
                          key={item}
                          className="rounded bg-accent px-2 py-1.5 text-accent-foreground"
                        >
                          {item}
                        </span>
                      ))}
                    </div>
                  </div>
                </div>
                <div className="flex justify-center gap-2">
                  {modes.map((mode) => (
                    <Button
                      key={mode}
                      size="sm"
                      variant={mode === action.mode ? "default" : "outline"}
                      onClick={() => setAction({ ...action, mode })}
                    >
                      {modeLabels[mode]}
                    </Button>
                  ))}
                </div>
              </>
            ) : (
              <form
                className="grid min-w-0 gap-4"
                onSubmit={(event) => {
                  event.preventDefault()
                  void submit()
                }}
              >
                <DialogHeader>
                  <DialogTitle>
                    {action.kind === "delete"
                      ? "删除主题"
                      : action.kind === "edit"
                        ? "编辑主题"
                        : "创建主题"}
                  </DialogTitle>
                  <DialogDescription className="break-all">
                    {action.kind === "delete"
                      ? "确定删除「" +
                        draft.name +
                        "」？使用该主题的用户将恢复默认主题。"
                      : "选择基础配色，为浅色和深色外观分别设置主色。"}
                  </DialogDescription>
                </DialogHeader>
                {action.kind !== "delete" && (
                  <>
                    <label className="grid gap-1.5">
                      主题名称
                      <Input
                        required
                        maxLength={32}
                        autoComplete="off"
                        value={draft.name}
                        onChange={(event) => {
                          setError("")
                          setAction({
                            ...action,
                            palette: { ...draft, name: event.target.value },
                          })
                        }}
                      />
                    </label>
                    <label className="grid gap-1.5">
                      基础配色
                      <select
                        className="h-9 rounded-md border bg-background px-2"
                        value={draft.base}
                        onChange={(event) =>
                          setAction({
                            ...action,
                            palette: { ...draft, base: event.target.value },
                          })
                        }
                      >
                        {presets.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.name}
                          </option>
                        ))}
                      </select>
                    </label>
                    <div className="grid grid-cols-2 gap-3">
                      {modes.map((mode) => (
                        <div key={mode} className="grid gap-2">
                          <PalettePreview palette={draft} mode={mode} />
                          <label className="flex flex-wrap items-center justify-between gap-1 text-xs">
                            {modeLabels[mode]}主色
                            <input
                              type="color"
                              className="h-8 w-14 cursor-pointer rounded border bg-background px-1"
                              value={draft[mode]}
                              onChange={(event) =>
                                setAction({
                                  ...action,
                                  palette: {
                                    ...draft,
                                    [mode]: event.target.value,
                                  },
                                })
                              }
                            />
                          </label>
                        </div>
                      ))}
                    </div>
                  </>
                )}
                {(error || failure) && (
                  <p role="alert" className="text-sm text-destructive">
                    {error || failure}
                  </p>
                )}
                <DialogFooter>
                  <Button
                    type="button"
                    disabled={busy}
                    variant="outline"
                    onClick={close}
                  >
                    取消
                  </Button>
                  <Button
                    disabled={disabled}
                    type="submit"
                    variant={
                      action.kind === "delete" ? "destructive" : "default"
                    }
                  >
                    {action.kind === "delete" ? "确认删除" : "保存主题"}
                  </Button>
                </DialogFooter>
              </form>
            )}
          </DialogContent>
        </Dialog>
      )}
    </div>
  )
}
