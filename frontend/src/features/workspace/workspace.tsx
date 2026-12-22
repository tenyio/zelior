import { useEffect, useState } from "react"
import {
  ArrowRight,
  RefreshCw,
  Settings2,
  Server,
  type LucideIcon,
} from "lucide-react"

import { PageHeader, HeaderButton } from "@/components/shared/page-header"
import { PageLink } from "@/components/shared/page-link"
import {
  messageHref,
  messageTime,
  useInbox,
  type InboxProps,
} from "@/features/settings/use-inbox"
import { messagePage } from "@/features/settings/settings-navigation"
import { StatusLabel } from "@/components/shared/status-label"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { operationLogsHref as logHref } from "@/features/audit/operation-log-location"
import { api, ApiError, type Account, type MonitorSnapshot } from "@/lib/api"
import { request } from "@/lib/http"
import type { NavigationLink } from "@/lib/menu-navigation"
import { cn } from "@/lib/utils"

import { useIsMobile, useIsTablet } from "@/hooks/use-mobile"
import { useUnsavedChanges } from "@/components/shared/unsaved-changes"
import { WorkspaceToolbar, EditableWidget } from "./workspace-editor"
import {
  availableWidgets,
  workspacePatch,
  widgetInfo,
  widgetSpan,
  type Widget,
  type WorkspacePreferences,
  type Device,
} from "./workspace-layout"
import { useWorkspacePreferences } from "./use-workspace-preferences"

type Summary = { total: number }
type Stat = {
  load: (token: string, signal: AbortSignal) => Promise<Summary>
}

const stats: Record<string, Stat> = {
  "/users": {
    load: async (token, signal) => {
      const { total } = await api.users(
        token,
        new URLSearchParams({ page_size: "1" }),
        signal
      )
      return { total }
    },
  },
  "/roles": {
    load: async (token, signal) => {
      const { total } = await api.roles(
        token,
        new URLSearchParams({ page_size: "1" }),
        signal
      )
      return { total }
    },
  },
  "/attachments": {
    load: async (token, signal) => {
      const { data } = await request<{ data: Summary }>(
        "/attachments?page_size=1",
        { token, signal }
      )
      return { total: data.total }
    },
  },
  [logHref]: {
    load: async (token, signal) => {
      const { total } = await api.operationLogs(
        token,
        new URLSearchParams({ page_size: "1" }),
        signal
      )
      return { total }
    },
  },
}

const shortcutDescriptions: Record<string, string> = {
  "/attachments": "文件、分组与存储策略",
  "/s3-associations": "按月查看与恢复附件关联",
  "/theme": "首页主题与外观预览",
  "/icons": "查找站点菜单图标",
  "/site-menus": "站点导航与层级",
  "/open-applications": "应用与客户端配置",
  "/jobs": "执行计划与运行记录",
  "/users": "账号与角色分配",
  "/roles": "角色与权限分配",
  [logHref]: "管理操作与执行结果",
  "/login-logs": "登录来源与失败原因",
  "/monitor": "运行状态与资源使用",
  "/system-settings": "站点、注册与通知设置",
  "/parameters": "自定义业务参数",
  "/dict-types": "字典类型与选项",
}

const panelClass = "surface min-w-0 min-h-full p-3 @md/workspace:p-4"
const panelHeader =
  "-mx-3 -mt-3 mb-3 flex min-h-12 flex-wrap items-center justify-between gap-2 border-b px-3 py-2 @md/workspace:-mx-4 @md/workspace:-mt-4 @md/workspace:px-4"
const dateFormat = new Intl.DateTimeFormat(undefined, {
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
})

export function Workspace({
  account,
  token,
  modules,
  onExpired,
}: {
  account: Account
  token: string
  modules: (NavigationLink & { icon: LucideIcon })[]
  onExpired: (token: string) => void
}) {
  const mobile = useIsMobile()
  const tablet = useIsTablet()
  const [preview, setPreview] = useState<Device>("desktop")
  const [draft, setDraft] = useState<WorkspacePreferences>()
  const [message, setMessage] = useState("")
  const [saving, setSaving] = useState(false)
  const [conflict, setConflict] = useState(false)
  const pages = modules.map((m) => m.id).join(",")
  const { saved, setSaved, permissionsChanged, error, reload } =
    useWorkspacePreferences(account.id, token, pages, !!draft, onExpired)
  const patch = saved && draft ? workspacePatch(saved, draft) : {}
  const dirty = !!(patch.desktop || patch.tablet || patch.mobile)
  const stale = conflict || permissionsChanged
  const notice =
    draft && permissionsChanged
      ? "工作台权限已变更，请重新加载最新布局后再编辑。"
      : message
  const { confirmLeave, prompt } = useUnsavedChanges(dirty, saving, true)
  const device = mobile
    ? "mobile"
    : draft
      ? preview
      : tablet
        ? "tablet"
        : "desktop"
  const rows = draft?.[device] ?? saved?.[device].widgets ?? []
  const allowed = availableWidgets(modules.map((m) => m.href))
  const visible = rows.filter(({ id }) => allowed.includes(id))
  function startEditing() {
    if (!saved) return
    setMessage("")
    setPreview(device)
    setDraft({
      desktop: saved.desktop.widgets,
      tablet: saved.tablet.widgets,
      mobile: saved.mobile.widgets,
    })
  }
  function leave() {
    confirmLeave(() => {
      setDraft(undefined)
      setMessage("")
      setConflict(false)
    })
  }
  async function save() {
    if (!draft || !dirty || saving || stale) return
    setSaving(true)
    setMessage("")
    try {
      const latest = await api.saveWorkspace(token, patch)
      setSaved(latest)
      setDraft(undefined)
      setMessage("工作台布局已保存。")
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onExpired(token)
      else {
        setConflict(e instanceof ApiError && e.status === 409)
        setMessage(
          e instanceof ApiError
            ? e.message
            : "未能确认保存结果，草稿已保留。请检查网络或重新加载。"
        )
      }
    } finally {
      setSaving(false)
    }
  }
  const [revision, setRevision] = useState(0)
  const [response, setResponse] = useState<{
    key: string
    summaries: Record<string, Summary | null>
  }>()
  const showMonitor = visible.some((row) => row.id === "monitor")
  const requested = new Set(
    visible
      .map((row) => widgetInfo[row.id].href)
      .filter((href) => Object.hasOwn(stats, href))
  )
  const moduleKey = [...requested].sort().join(",")
  const requestKey = JSON.stringify([token, moduleKey, revision])
  const summaries =
    response?.key === requestKey ? response.summaries : undefined
  const busy = !!moduleKey && !summaries
  const snapshot = useMonitorSnapshot(showMonitor, token, revision, onExpired)
  const refreshing = busy || (showMonitor && snapshot === undefined)

  useEffect(() => {
    if (!moduleKey) return
    const controller = new AbortController()
    const hrefs = moduleKey.split(",")
    void Promise.allSettled(
      hrefs.map((href) => stats[href].load(token, controller.signal))
    ).then((results) => {
      if (controller.signal.aborted) return
      if (
        results.some(
          (item) =>
            item.status === "rejected" &&
            item.reason instanceof ApiError &&
            item.reason.status === 401
        )
      ) {
        onExpired(token)
        return
      }
      setResponse({
        key: requestKey,
        summaries: Object.fromEntries(
          results.map((item, index) => [
            hrefs[index],
            item.status === "fulfilled" ? item.value : null,
          ])
        ),
      })
    })
    return () => controller.abort()
  }, [moduleKey, onExpired, requestKey, token])

  function renderWidget(item: Widget) {
    if (item.id === "monitor") return <ServiceSummary snapshot={snapshot} />
    if (item.id === "activity")
      return (
        <RecentMessages
          token={token}
          onExpired={onExpired}
          revision={revision}
          limit={item.limit ?? 5}
        />
      )
    if (item.id === "shortcuts") {
      const shortcuts = modules.filter((m) => !item.hidden?.includes(m.id))
      return (
        <section className={cn(panelClass, "@container/shortcuts")}>
          <div className={panelHeader}>
            <h2 className="font-semibold">快捷访问</h2>
          </div>
          {shortcuts.length === 0 ? (
            <p className="text-sm text-muted-foreground">暂无快捷访问项。</p>
          ) : (
            <div className="grid grid-cols-2 gap-1 @min-[15rem]/shortcuts:grid-cols-3 @min-[21rem]/shortcuts:grid-cols-4 @min-[36rem]/shortcuts:grid-cols-6">
              {shortcuts.map(({ href, label, icon: Icon }) => (
                <PageLink
                  key={href}
                  href={href}
                  title={shortcutDescriptions[href]}
                  className="group flex min-w-0 flex-col items-center gap-1.5 rounded-lg py-2 transition-colors hover:bg-muted/65 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                >
                  <span className="grid size-9 place-items-center rounded-lg bg-muted text-muted-foreground group-hover:bg-primary/10 group-hover:text-primary">
                    <Icon className="size-4" aria-hidden="true" />
                  </span>
                  <span className="max-w-full truncate text-sm">{label}</span>
                </PageLink>
              ))}
            </div>
          )}
        </section>
      )
    }
    const { href, label } = widgetInfo[item.id]
    const Icon = modules.find((m) => m.href === href)?.icon
    const summary = summaries?.[href]
    return (
      <PageLink
        href={href}
        className="surface group @container/stat flex h-full min-h-24 items-center gap-3 p-3 transition-colors hover:border-primary/40 focus-visible:ring-2 focus-visible:ring-ring @2xl/workspace:min-h-[6.875rem] @2xl/workspace:p-4"
      >
        {Icon && (
          <span className="hidden size-10 shrink-0 place-items-center rounded-full bg-muted text-muted-foreground group-hover:text-primary @min-[9rem]/stat:grid">
            <Icon className="size-5" aria-hidden="true" />
          </span>
        )}
        <div className="grid min-w-0 gap-1">
          <h2 className="text-sm text-muted-foreground">{label}</h2>
          {busy ? (
            <Skeleton className="h-7 w-14" />
          ) : summary ? (
            <span className="text-xl font-semibold wrap-anywhere tabular-nums @2xl/workspace:text-2xl">
              {summary.total.toLocaleString()}
            </span>
          ) : (
            <span className="text-sm text-destructive">读取失败</span>
          )}
        </div>
      </PageLink>
    )
  }
  return (
    <section
      aria-busy={saving}
      inert={saving}
      className="@container/workspace grid min-w-0 grid-cols-1 gap-5"
    >
      {draft ? (
        <WorkspaceToolbar
          mobile={mobile}
          device={device}
          onDevice={setPreview}
          dirty={dirty && !stale && !saving}
          allowed={allowed}
          onBack={leave}
          onSave={save}
          draft={draft}
          onChange={(next) => setDraft({ ...draft, [device]: next })}
        />
      ) : (
        <PageHeader
          title="工作台"
          description={
            "欢迎回来，" + (account.display_name || account.username)
          }
          actions={
            moduleKey || showMonitor
              ? [
                  {
                    label: "刷新",
                    icon: (
                      <RefreshCw
                        className={cn(refreshing && "motion-safe:animate-spin")}
                      />
                    ),
                    onClick: () => {
                      reload()
                      setRevision((v) => v + 1)
                    },
                    disabled: refreshing,
                  },
                ]
              : []
          }
        >
          <HeaderButton
            disabled={!saved || permissionsChanged || !!error}
            onClick={startEditing}
          >
            <Settings2 />
            设置
          </HeaderButton>
        </PageHeader>
      )}
      {error && (
        <div
          role="alert"
          className="flex items-center gap-2 text-sm text-destructive"
        >
          {error}
          <Button variant="outline" onClick={reload}>
            重试
          </Button>
        </div>
      )}
      {saving && (
        <p role="status" className="text-sm text-muted-foreground">
          正在保存布局…
        </p>
      )}
      {notice && !error && (
        <p
          role="status"
          className={cn(
            "text-sm",
            draft ? "text-destructive" : "text-muted-foreground"
          )}
        >
          {notice}
          {stale && draft && (
            <Button variant="outline" className="ml-2" onClick={leave}>
              重新加载
            </Button>
          )}
        </p>
      )}
      <div
        className={cn(
          "grid w-full min-w-0 grid-cols-12 gap-2.5",
          draft && device === "mobile" && "mx-auto max-w-[26rem]",
          draft && device === "tablet" && "mx-auto max-w-[51rem]"
        )}
      >
        {!saved && !error && <Skeleton className="col-span-full h-24" />}
        {saved && !visible.length && (
          <div
            className={cn(
              panelClass,
              "col-span-full text-center text-sm text-muted-foreground"
            )}
          >
            {draft
              ? "请通过「添加部件」选择要展示的内容。"
              : "当前没有可显示的部件，请点击「设置」添加。"}
          </div>
        )}
        {visible.map((item) => {
          const span = widgetSpan(item, visible, device)
          return (
            <div
              key={item.id}
              className="flex min-w-0 flex-col rounded-xl data-drop:ring-2 data-drop:ring-primary"
              data-widget={item.id}
              style={{ gridColumn: "span " + span * 2 }}
            >
              {draft ? (
                <EditableWidget
                  item={item}
                  rows={rows}
                  visible={visible}
                  modules={modules}
                  span={span}
                  mobile={device === "mobile"}
                  onChange={(next) => setDraft({ ...draft, [device]: next })}
                >
                  {renderWidget(item)}
                </EditableWidget>
              ) : (
                <div
                  className={cn(
                    "overflow-auto rounded-xl",
                    !item.height && "grow"
                  )}
                  style={{ height: item.height }}
                >
                  {renderWidget(item)}
                </div>
              )}
            </div>
          )
        })}
      </div>
      {prompt}
    </section>
  )
}

function RecentMessages({
  limit,
  revision,
  ...props
}: InboxProps & { limit: number; revision: number }) {
  const { data, error, reload } = useInbox(
    props,
    new URLSearchParams({ status: "unread", page_size: String(limit) }),
    revision
  )
  return (
    <section
      className={cn(panelClass, "@container/activity")}
      aria-busy={!data && !error}
    >
      <div className={cn(panelHeader, "mb-0")}>
        <h2 className="flex items-center gap-2 font-semibold">
          消息通知
          {!!data?.unread && (
            <span
              className="rounded-full bg-primary px-1.5 py-0.5 text-xs text-primary-foreground"
              aria-label={data.unread + " 条未读"}
            >
              {data.unread}
            </span>
          )}
        </h2>
        <Button asChild variant="ghost" size="sm">
          <PageLink href={messagePage.href}>
            查看全部 <ArrowRight aria-hidden="true" />
          </PageLink>
        </Button>
      </div>
      {error ? (
        <Button variant="ghost" onClick={reload}>
          {error}
        </Button>
      ) : !data ? (
        <Skeleton className="mt-3 h-12" />
      ) : !data.items.length ? (
        <p className="py-10 text-center text-sm text-muted-foreground">
          暂无未读消息
        </p>
      ) : (
        <ul className="divide-y">
          {data.items.map((item) => (
            <li key={item.id}>
              <PageLink
                className="group -mx-2 flex items-center gap-3 rounded-md px-2 py-3 hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring"
                href={messageHref(item)}
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2 text-sm font-medium">
                    {!item.read_at && (
                      <span className="size-1.5 shrink-0 rounded-full bg-primary">
                        <span className="sr-only">未读</span>
                      </span>
                    )}
                    <span className="truncate">{item.title}</span>
                  </div>
                  <p className="mt-1 truncate text-xs text-muted-foreground">
                    {item.body}
                  </p>
                </div>
                <time
                  className="shrink-0 text-xs text-muted-foreground"
                  dateTime={item.created_at}
                  title={new Date(item.created_at).toLocaleString()}
                >
                  {messageTime(item.created_at)}
                </time>
              </PageLink>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function useMonitorSnapshot(
  enabled: boolean,
  token: string,
  revision: number,
  onExpired: (token: string) => void
) {
  const [response, setResponse] = useState<{
    token: string
    revision: number
    snapshot: MonitorSnapshot | null
  }>()
  if (!enabled && response) setResponse(undefined)

  useEffect(() => {
    if (!enabled) return
    const controller = new AbortController()
    api
      .monitor(token, controller.signal)
      .then((snapshot) => {
        if (!controller.signal.aborted)
          setResponse({ token, revision, snapshot })
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return
        if (error instanceof ApiError && error.status === 401) onExpired(token)
        else setResponse({ token, revision, snapshot: null })
      })
    return () => controller.abort()
  }, [enabled, token, revision, onExpired])

  return response?.token === token && response.revision === revision
    ? response.snapshot
    : undefined
}

function ServiceSummary({
  snapshot,
}: {
  snapshot: MonitorSnapshot | null | undefined
}) {
  return (
    <section
      className={cn(
        panelClass,
        "flex flex-wrap items-center gap-x-6 gap-y-3 text-sm"
      )}
      aria-busy={snapshot === undefined}
    >
      <h2 className="flex items-center gap-2 font-semibold">
        <Server aria-hidden="true" className="size-4 text-muted-foreground" />
        服务状态
      </h2>
      {snapshot === undefined ? (
        <Skeleton className="h-5 w-44 max-w-full" />
      ) : snapshot === null ? (
        <p className="text-muted-foreground">无法读取服务状态，请刷新重试。</p>
      ) : (
        <>
          <StatusLabel
            tone={snapshot.status === "HEALTHY" ? "success" : "warning"}
          >
            {snapshot.status === "HEALTHY" ? "运行正常" : "依赖异常"}
          </StatusLabel>
          <span className="wrap-anywhere text-muted-foreground">
            应用版本 {snapshot.version}
          </span>
          <span className="text-muted-foreground">{snapshot.go_version}</span>
          <time
            className="text-xs text-muted-foreground"
            dateTime={snapshot.checked_at}
          >
            检查于 {dateFormat.format(new Date(snapshot.checked_at))}
          </time>
        </>
      )}
      <PageLink
        className="ml-auto flex items-center gap-1 font-medium text-primary hover:underline"
        href="/monitor"
      >
        服务监控 <ArrowRight className="size-4" aria-hidden="true" />
      </PageLink>
    </section>
  )
}
