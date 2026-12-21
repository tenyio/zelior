import { useEffect, useLayoutEffect, useRef, useState } from "react"
import {
  Check,
  ExternalLink,
  Eye,
  Monitor,
  Palette,
  RotateCcw,
  Smartphone,
  Tablet,
} from "lucide-react"
import { Switch, Tabs } from "radix-ui"
import { HeaderButton, PageHeader } from "@/components/shared/page-header"
import { useUnsavedChanges } from "@/components/shared/unsaved-changes"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import HomeRoute from "@/features/home/home-route"
import "@/features/home/home.css"
import type { ContentProps } from "@/features/content/use-content"
import type { ParameterProps } from "@/features/parameters/parameters"
import {
  api,
  ApiError,
  mutationFailure,
  type Account,
  type Parameter,
} from "@/lib/api"
import {
  defaultHomeTheme,
  homeOptions,
  homePalettes,
  homeThemeKey,
  readHomeTheme,
  footerURL,
  parseColor,
  portraits,
  sameHomeTheme,
  serializeHomeTheme,
  type HomeTheme,
} from "@/lib/home-theme"
import { ThemeColors, FooterFields, ExtensionFields } from "./home-fields"
import { cn } from "@/lib/utils"

type Snapshot = { row?: Parameter; theme: HomeTheme; explicitOff?: boolean }
const groups = ["基本样式", "主页设置", "快捷导航", "底部", "扩展设置"] as const
const devices = [
  { name: "桌面端", icon: Monitor, width: 1280, height: 720 },
  { name: "平板端", icon: Tablet, width: 820, height: 1080 },
  { name: "手机端", icon: Smartphone, width: 390, height: 844 },
]
const roles = ["控制台用户", "普通用户", "访客"]

async function readTheme(
  token: string,
  signal: AbortSignal
): Promise<Snapshot> {
  for (let page = 1; ; page++) {
    const result = await api.parameters(
      token,
      new URLSearchParams({
        keyword: homeThemeKey,
        page: String(page),
        page_size: "50",
      }),
      signal
    )
    const row = result.data.find((item) => item.key === homeThemeKey)
    if (row) {
      const stored = JSON.parse(row.value)
      const theme = readHomeTheme(stored)
      if (row.value_type !== "JSON" || !theme)
        throw new Error("Invalid home theme")
      return { row, theme, explicitOff: stored.enabled === false }
    }
    if (page * result.page_size >= result.total)
      return { theme: defaultHomeTheme }
  }
}

// Scale the same page users see, keeping its responsive breakpoints independent
// from the editor width. No draft or account information is sent to a preview URL.
function Canvas({
  device,
  role,
  theme,
  account,
}: {
  device: number
  role: number
  theme: HomeTheme
  account: Account
}) {
  const ref = useRef<HTMLDivElement>(null)
  const { width, height } = devices[device]
  useLayoutEffect(() => {
    const frame = ref.current!
    const observer = new ResizeObserver(([entry]) => {
      const size = entry.contentRect
      frame.style.setProperty(
        "--zoom",
        String(Math.min(size.width / width, size.height / height))
      )
    })
    observer.observe(frame)
    return () => observer.disconnect()
  }, [width, height])
  return (
    <div ref={ref} className="relative size-full overflow-hidden" inert>
      <div
        style={{
          width,
          height,
          transform: "translate(-50%,-50%) scale(var(--zoom,0))",
        }}
        className="absolute top-1/2 left-1/2 overflow-hidden rounded-2xl shadow-lg ring-1 ring-slate-300"
      >
        <HomeRoute
          preview={theme}
          account={role === 2 ? undefined : account}
          canEnter={role === 0}
        />
      </div>
    </div>
  )
}

function ThemeFields({
  revision,
  access,
  theme,
  change,
}: {
  revision: number
  access: ContentProps
  theme: HomeTheme
  change: (next: HomeTheme) => void
}) {
  function toggle(key: keyof typeof homeOptions, label: string) {
    return (
      <div key={key} className="flex items-center justify-between gap-5 py-3.5">
        <div>
          <p className="font-medium">{homeOptions[key]}</p>
          <p className="mt-1 text-xs leading-5 text-muted-foreground">
            {label}
          </p>
        </div>
        <Switch.Root
          aria-label={homeOptions[key]}
          disabled={key === "avatar_breathing" && !theme.motion}
          checked={theme[key]}
          onCheckedChange={(value) => change({ ...theme, [key]: value })}
          className="h-5 w-9 shrink-0 cursor-pointer rounded-full bg-muted-foreground/45 p-0.5 disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:bg-primary"
        >
          <Switch.Thumb className="block size-4 rounded-full bg-background shadow-sm transition-transform data-[state=checked]:translate-x-4 data-[state=checked]:bg-primary-foreground" />
        </Switch.Root>
      </div>
    )
  }
  return (
    <Tabs.Root defaultValue={groups[0]} className="min-w-0 text-sm">
      <div className="border-b px-4">
        {toggle(
          "enabled",
          "开启后，访客也可查看首页。关闭后，访问 / 将跳转到工作台，已保存的主题仍可编辑和预览。"
        )}
      </div>
      <Tabs.List
        aria-label="主题设置"
        className="flex gap-3 overflow-x-auto border-b px-4 sm:gap-5"
      >
        {groups.map((name) => (
          <Tabs.Trigger
            key={name}
            value={name}
            className="cursor-pointer border-b-2 border-transparent py-3 text-xs whitespace-nowrap text-muted-foreground data-[state=active]:border-primary data-[state=active]:font-medium data-[state=active]:text-foreground sm:text-sm"
          >
            {name}
          </Tabs.Trigger>
        ))}
      </Tabs.List>
      <Tabs.Content value={groups[0]} className="p-4">
        <h2 className="font-medium">首页配色</h2>
        <div className="mt-3 grid grid-cols-2 gap-3 @min-[600px]/appearance:grid-cols-4">
          {(Object.keys(homePalettes) as (keyof typeof homePalettes)[]).map(
            (key) => (
              <button
                type="button"
                key={key}
                aria-pressed={theme.palette === key}
                onClick={() => change({ ...theme, palette: key })}
                className="cursor-pointer overflow-hidden rounded-lg border text-left aria-pressed:ring-2 aria-pressed:ring-primary"
              >
                <span
                  className="developer-home h-16"
                  data-palette={key}
                  aria-hidden="true"
                >
                  <span className="size-6 rounded-full border-2 border-white bg-[var(--accent)] shadow-sm" />
                </span>
                <span className="flex items-center justify-between px-2.5 py-2 text-xs">
                  {homePalettes[key]}
                  {key === theme.palette && <Check className="size-3.5" />}
                </span>
              </button>
            )
          )}
        </div>
        <p className="mt-4 text-xs leading-5 text-muted-foreground">
          配色应用于公开首页。控制台和个人中心仍使用系统设置中的主题。
        </p>
        <div className="mt-4 divide-y border-t">
          <ThemeColors theme={theme} change={change} />
          {toggle(
            "colorful",
            "根据当前用户的头像自动取色。访客或无法取色时使用恒星色和卫星色。"
          )}
          <div className="flex flex-wrap items-center justify-between gap-3 py-3">
            <span>头像大小</span>
            <div className="flex rounded-lg bg-muted p-1">
              {(Object.keys(portraits) as (keyof typeof portraits)[]).map(
                (key) => (
                  <Button
                    key={key}
                    size="sm"
                    variant="ghost"
                    className="aria-pressed:bg-background aria-pressed:shadow-xs"
                    aria-pressed={theme.portrait === key}
                    onClick={() => change({ ...theme, portrait: key })}
                  >
                    {portraits[key]}
                  </Button>
                )
              )}
            </div>
          </div>
          {toggle(
            "motion",
            "开启头像和按钮的交互动效。设备选择减少动态效果时，关闭循环动画。"
          )}
          {toggle(
            "avatar_breathing",
            theme.motion
              ? "让登录用户的头像外圈随主题色缓慢明暗交替。"
              : "开启上方的动效后可用。"
          )}
        </div>
      </Tabs.Content>
      <Tabs.Content value={groups[1]} className="divide-y px-4">
        {toggle("navigation", "显示菜单管理中设置的主菜单，未设置时自动隐藏。")}
        {toggle("username", "在显示名称下方显示本人的 @账号。")}
        {toggle("bio", "显示当前登录用户填写的个人简介。")}
        {toggle("links", "显示当前登录用户添加的个人链接。")}
        {toggle("profile", "为能进入工作台的用户额外显示个人中心按钮。")}
        {toggle("messages", "向登录用户显示消息入口。")}
        <p className="py-4 text-xs leading-5 text-muted-foreground">
          点击头像或主按钮时，访客前往登录，普通用户进入个人中心，有控制台权限的用户进入工作台。
        </p>
      </Tabs.Content>
      <Tabs.Content value={groups[2]} className="p-4">
        <FooterFields
          key={revision}
          shortcuts
          access={access}
          theme={theme}
          change={change}
        />
      </Tabs.Content>
      <Tabs.Content value={groups[3]} className="p-4">
        <label htmlFor="home-designer" className="font-medium">
          版权名称
        </label>
        <div className="mt-3 flex max-w-md items-center gap-3">
          <span className="shrink-0 text-muted-foreground">©</span>
          <Input
            id="home-designer"
            placeholder="tenyon"
            maxLength={40}
            value={theme.designer}
            onChange={(event) =>
              change({ ...theme, designer: event.target.value })
            }
          />
        </div>
        <p className="mt-2 text-xs leading-5 text-muted-foreground">
          首页底部显示 © {theme.designer.trim() || "tenyon"}版权所有 ·
          架构于Zeilor。
        </p>
        <FooterFields
          key={revision}
          access={access}
          theme={theme}
          change={change}
        />
      </Tabs.Content>
      <Tabs.Content value={groups[4]} className="p-4">
        <ExtensionFields theme={theme} change={change} />
      </Tabs.Content>
    </Tabs.Root>
  )
}

export default function HomeThemeSettings({
  token,
  onExpired,
  can,
  account,
}: ParameterProps & { account: Account }) {
  const [snapshot, setSnapshot] = useState<Snapshot>()
  const [draft, setDraft] = useState(defaultHomeTheme)
  const [failure, setFailure] = useState<{ message: string; stale: boolean }>()
  const [revision, reload] = useState(0)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)
  const [preview, setPreview] = useState(false)
  const [role, setRole] = useState(0)
  const [device, setDevice] = useState(0)
  const dirty = !!snapshot && !sameHomeTheme(snapshot.theme, draft)
  // Allow removing an explicit false saved by beta.1 without toggling the
  // public homepage on, and without treating a clean form as unsaved.
  const canSave = dirty || snapshot?.explicitOff
  const theme =
    draft.designer === snapshot?.theme.designer
      ? draft
      : { ...draft, designer: draft.designer.trim() }
  const value = serializeHomeTheme(theme, snapshot?.row?.value)
  const { prompt, confirmLeave } = useUnsavedChanges(dirty, saving, true)
  const invalid =
    !parseColor(draft.stellar) || !parseColor(draft.satellite)
      ? "请检查基本样式中的恒星色和卫星色。"
      : draft.shortcuts.some(
            (row) => !row.text.trim() || !row.url || !footerURL(row.url)
          )
        ? "请填写快捷导航名称和有效链接。"
        : draft.footer.some(
              (row) => !row.text.trim() || !footerURL(row.url ?? "")
            )
          ? "请填写底部信息文本并检查链接格式。"
          : Array.from(value).length > 4096
            ? "主题配置超过 4096 字符，请精简后保存。"
            : ""
  const disabled =
    !snapshot ||
    saving ||
    !!failure?.stale ||
    !can(snapshot.row ? "system:parameter:update" : "system:parameter:create")
  useEffect(() => {
    const controller = new AbortController()
    readTheme(token, controller.signal)
      .then((result) => {
        if (controller.signal.aborted) return
        setSnapshot(result)
        setDraft(result.theme)
      })
      .catch((reason) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else
          setFailure({
            message:
              reason instanceof ApiError
                ? reason.message
                : "无法读取首页主题，请检查首页主题参数。",
            stale: true,
          })
      })
    return () => controller.abort()
  }, [token, onExpired, revision])
  function change(theme: HomeTheme) {
    setDraft(theme)
    setSaved(false)
  }
  async function save() {
    if (invalid || !canSave || disabled || !snapshot) return
    setSaving(true)
    setFailure(undefined)
    const { row } = snapshot
    try {
      const result = row
        ? await api.updateParameter(token, row.id, {
            version: row.version,
            description: row.description,
            value,
          })
        : await api.createParameter(token, {
            key: homeThemeKey,
            value_type: "JSON",
            value,
            description: "首页主题与快捷入口",
          })
      setDraft(theme)
      setSnapshot({ theme, row: result.data })
      setSaved(true)
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else {
        const error = mutationFailure(reason)
        setFailure({
          ...error,
          stale:
            error.stale ||
            (reason instanceof ApiError && reason.status === 409),
        })
      }
    } finally {
      setSaving(false)
    }
  }
  const controls = (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <div
        role="group"
        aria-label="预览设备"
        className="flex gap-1 rounded-lg bg-muted p-1"
      >
        {devices.map(({ name, icon: Icon }, index) => (
          <Button
            key={name}
            size="icon-sm"
            variant="ghost"
            title={name}
            aria-label={name}
            aria-pressed={index === device}
            onClick={() => setDevice(index)}
            className="aria-pressed:bg-background aria-pressed:shadow-xs"
          >
            <Icon />
          </Button>
        ))}
      </div>
      <select
        aria-label="预览身份"
        value={role}
        onChange={(e) => setRole(Number(e.target.value))}
        className="h-9 rounded-lg border bg-background px-2 text-sm"
      >
        {roles.map((name, index) => (
          <option key={name} value={index}>
            {name}
          </option>
        ))}
      </select>
    </div>
  )
  return (
    <section className="@container/appearance grid min-w-0 grid-cols-1 gap-5">
      {prompt}
      <PageHeader
        title={
          <>
            <Palette />
            主题
          </>
        }
        actions={[
          {
            label: "预览",
            icon: <Eye />,
            onClick: () => setPreview(true),
            disabled: !snapshot,
          },
        ]}
      >
        <HeaderButton
          variant="default"
          onClick={() => void save()}
          disabled={disabled || !canSave || !!invalid}
        >
          {saving ? "保存中…" : "保存"}
        </HeaderButton>
      </PageHeader>
      {invalid && (
        <p role="alert" className="text-sm text-destructive">
          {invalid}
        </p>
      )}
      {failure && (
        <div
          role="alert"
          className="surface flex flex-wrap items-center justify-between gap-2 p-4 text-sm text-destructive"
        >
          {failure.message}
          {failure.stale && (
            <Button
              variant="outline"
              onClick={() =>
                confirmLeave(() => {
                  setSnapshot(undefined)
                  setFailure(undefined)
                  setSaved(false)
                  reload((n) => n + 1)
                })
              }
            >
              重新加载
            </Button>
          )}
        </div>
      )}
      {!snapshot ? (
        !failure && <p role="status">正在读取主题…</p>
      ) : (
        <>
          <div className="surface min-w-0 overflow-hidden">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
              <div className="flex items-center gap-2">
                <h2 className="text-base font-semibold">开发者主页</h2>
                <span
                  role="status"
                  className={cn(
                    "text-xs",
                    dirty ? "text-amber-600" : "text-muted-foreground"
                  )}
                >
                  {dirty
                    ? "未保存"
                    : saved
                      ? "已保存"
                      : snapshot.theme.enabled
                        ? "已开启"
                        : "未开启"}
                </span>
              </div>
              <div className="flex gap-1">
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={disabled || sameHomeTheme(draft, defaultHomeTheme)}
                  onClick={() => change(defaultHomeTheme)}
                >
                  <RotateCcw />
                  恢复默认
                </Button>
                {snapshot.theme.enabled && (
                  <Button asChild size="sm" variant="ghost">
                    <a href="/" target="_blank" rel="noopener noreferrer">
                      <ExternalLink />
                      打开首页
                    </a>
                  </Button>
                )}
              </div>
            </div>
            <div inert={disabled} className="min-w-0">
              <ThemeFields
                revision={snapshot.row?.version ?? 0}
                access={{ token, onExpired, can, accountID: account.id }}
                theme={draft}
                change={change}
              />
            </div>
          </div>
          <Dialog open={preview} onOpenChange={setPreview}>
            <DialogContent
              aria-describedby={undefined}
              className="grid h-[92dvh] grid-rows-[auto_minmax(0,1fr)] sm:max-w-[94vw]"
            >
              <DialogTitle className="sr-only">预览首页主题</DialogTitle>
              <div className="mx-auto w-full max-w-md pr-8">{controls}</div>
              <Canvas
                account={account}
                theme={draft}
                device={device}
                role={role}
              />
            </DialogContent>
          </Dialog>
        </>
      )}
    </section>
  )
}
