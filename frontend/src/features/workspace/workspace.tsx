import { useEffect, useState } from "react"
import { ArrowRight, RefreshCw, type LucideIcon } from "lucide-react"

import { PageLink } from "@/components/shared/page-link"
import { Avatar, AvatarFallback } from "@/components/ui/avatar"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import {
  operationLogDetailHref,
  operationLogsHref as logHref,
} from "@/features/audit/operation-log-location"
import { api, ApiError, type Account, type OperationLog } from "@/lib/api"
import type { NavigationLink } from "@/lib/menu-navigation"
import { operationLabels } from "@/lib/operation-labels"
import { cn } from "@/lib/utils"

import { useWorkspacePreferences } from "./use-workspace-preferences"

type Summary = { total: number; recent?: OperationLog[] }
type Stat = {
  title: string
  description: string
  load: (token: string, signal: AbortSignal) => Promise<Summary>
}

const stats: Record<string, Stat> = {
  "/users": {
    title: "用户总数",
    description: "查看账号与角色分配",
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
    title: "角色总数",
    description: "查看角色与授权",
    load: async (token, signal) => {
      const { total } = await api.roles(
        token,
        new URLSearchParams({ page_size: "1" }),
        signal
      )
      return { total }
    },
  },
  "/menus": {
    title: "菜单节点",
    description: "查看目录、页面及按钮权限",
    load: async (token, signal) => ({
      total: (await api.menus(token, signal)).length,
    }),
  },
  [logHref]: {
    title: "操作记录",
    description: "查询管理操作与结果",
    load: async (token, signal) => {
      const { total, data } = await api.operationLogs(
        token,
        new URLSearchParams({ page_size: "5" }),
        signal
      )
      return { total, recent: data }
    },
  },
}

const panelClass = "rounded-xl border bg-card text-card-foreground shadow-xs"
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
  canReadOperationLog,
  onExpired,
}: {
  account: Account
  token: string
  modules: (NavigationLink & { icon: LucideIcon })[]
  canReadOperationLog: boolean
  onExpired: (token: string) => void
}) {
  const { preferences } = useWorkspacePreferences(account.id)
  const [revision, setRevision] = useState(0)
  const [response, setResponse] = useState<{
    key: string
    summaries: Record<string, Summary | null>
  }>()
  const cards = preferences.summary
    ? modules.filter(({ href }) => Object.hasOwn(stats, href))
    : []
  const showActivity = preferences.activity && modules.some(({ href }) => href === logHref)
  const requested = new Set(cards.map(({ href }) => href))
  if (showActivity) requested.add(logHref)
  const moduleKey = [...requested].sort().join(",")
  const requestKey = JSON.stringify([token, moduleKey, revision])
  const summaries =
    response?.key === requestKey ? response.summaries : undefined
  const busy = !!moduleKey && !summaries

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

  return (
    <section
      data-workspace-theme={preferences.theme}
      style={preferences.font === "system" ? { fontFamily: "system-ui, sans-serif" } : undefined}
      className={cn(
        "grid min-w-0 gap-5 sm:gap-6",
        preferences.theme !== "inherit" && "rounded-xl border bg-background p-4 text-foreground sm:p-6",
      )}
    >
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">工作台</h1>
          <p className="text-muted-foreground">
            欢迎回来，{account.display_name || account.username}。
          </p>
        </div>
        {!!moduleKey && (
          <Button
            variant="outline"
            size="lg"
            className="rounded-md px-3"
            disabled={busy}
            onClick={() => setRevision((previous) => previous + 1)}
          >
            刷新数据 <RefreshCw aria-hidden="true" />
          </Button>
        )}
      </div>

      {!preferences.shortcuts && !showActivity && cards.length === 0 && (
        <div className={cn(panelClass, "grid justify-items-start gap-2 p-5")}>
          <p className="text-sm text-muted-foreground">当前没有可显示的工作台模块。</p>
          <PageLink href="/settings/display" className="text-sm font-medium text-primary underline underline-offset-4">
            调整工作台显示
          </PageLink>
        </div>
      )}

      {cards.length > 0 && (
        <section
          aria-label="数据概览"
          aria-busy={busy}
          className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4"
        >
          {cards.map(({ href, icon: Icon }) => {
            const summary = summaries?.[href]
            return (
              <div
                key={href}
                className={cn(panelClass, "grid min-w-0 gap-3 p-5")}
              >
                <div className="flex items-center justify-between gap-2">
                  <h2 className="text-sm font-medium">{stats[href].title}</h2>
                  <Icon
                    className="size-4 text-muted-foreground"
                    aria-hidden="true"
                  />
                </div>
                {busy ? (
                  <Skeleton className="h-8 w-16" />
                ) : (
                  <div className="text-2xl font-bold tabular-nums">
                    {summary?.total.toLocaleString() ?? "—"}
                  </div>
                )}
                {summary === null && (
                  <p className="text-xs text-muted-foreground">读取失败</p>
                )}
              </div>
            )
          })}
        </section>
      )}

      {(preferences.shortcuts || showActivity) && <div
        className={cn(
          "grid min-w-0 gap-4",
          preferences.shortcuts && showActivity && "lg:grid-cols-[4fr_3fr]"
        )}
      >
        {preferences.shortcuts && <section className={cn(panelClass, "min-w-0 p-5")}>
          <h2 className="mb-4 font-semibold">快捷入口</h2>
          {modules.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              当前账号还没有可访问的管理模块。
            </p>
          ) : (
            <div className="grid gap-3 sm:grid-cols-2">
              {modules.map(({ href, label, icon: Icon }) => (
                <PageLink
                  key={href}
                  href={href}
                  className="group flex min-w-0 items-center gap-3 rounded-lg border p-3 transition-colors hover:bg-muted/65 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                >
                  <span className="grid size-9 shrink-0 place-items-center rounded-md bg-muted text-muted-foreground group-hover:text-foreground">
                    <Icon className="size-4" aria-hidden="true" />
                  </span>
                  <span className="grid min-w-0 flex-1 gap-0.5">
                    <span className="truncate text-sm font-medium">
                      {label}
                    </span>
                    {stats[href] && (
                      <span className="text-xs text-muted-foreground">
                        {stats[href].description}
                      </span>
                    )}
                  </span>
                  <ArrowRight
                    className="size-4 shrink-0 text-muted-foreground"
                    aria-hidden="true"
                  />
                </PageLink>
              ))}
            </div>
          )}
        </section>}

        {showActivity && (
          <RecentActivity
            logs={summaries?.[logHref]?.recent}
            busy={busy}
            canReadDetails={canReadOperationLog}
          />
        )}
      </div>}
    </section>
  )
}

function RecentActivity({
  logs,
  busy,
  canReadDetails,
}: {
  logs: OperationLog[] | undefined
  busy: boolean
  canReadDetails: boolean
}) {
  return (
    <section className={cn(panelClass, "min-w-0 p-5")} aria-busy={busy}>
      <div className="mb-3 flex items-center justify-between gap-2">
        <h2 className="font-semibold">最近操作</h2>
        <Button asChild variant="ghost" size="sm">
          <PageLink href={logHref}>
            查看全部 <ArrowRight aria-hidden="true" />
          </PageLink>
        </Button>
      </div>
      {busy ? (
        <div className="grid gap-3">
          <Skeleton className="h-9" />
          <Skeleton className="h-9" />
          <Skeleton className="h-9" />
        </div>
      ) : !logs?.length ? (
        <p className="text-sm text-muted-foreground">
          {logs ? "暂无操作记录。" : "无法读取最近操作，请刷新数据。"}
        </p>
      ) : (
        <ul className="divide-y">
          {logs.map((log) => {
            const actor = log.actor_username ?? `账号 ID ${log.actor_id}`
            const operation = operationLabels[log.operation_code] ?? log.operation_code
            return (
              <li
                key={log.id}
                className="flex min-w-0 items-center gap-3 py-2.5 first:pt-0 last:pb-0"
              >
                <Avatar className="size-8 shrink-0" aria-hidden="true">
                  <AvatarFallback className="text-xs">
                    {Array.from(actor).slice(0, 2).join("").toUpperCase()}
                  </AvatarFallback>
                </Avatar>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">
                    {canReadDetails ? (
                      <PageLink
                        href={operationLogDetailHref(log.id)}
                        className="rounded-sm hover:underline focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                      >
                        {operation}
                      </PageLink>
                    ) : (
                      operation
                    )}
                  </p>
                  <p className="truncate text-xs text-muted-foreground">
                    {actor}
                  </p>
                </div>
                <div className="shrink-0 text-right">
                  <p
                    className={cn(
                      "text-xs font-medium",
                      log.result === "FAILURE" && "text-destructive"
                    )}
                  >
                    {log.result === "SUCCESS" ? "成功" : "失败"}
                  </p>
                  <time
                    className="text-xs text-muted-foreground"
                    dateTime={log.created_at}
                  >
                    {dateFormat.format(new Date(log.created_at))}
                  </time>
                </div>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
