import { useEffect, useState, type ReactNode } from "react"
import { Clock, Database, Layers, ListChecks, RefreshCw, Server } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { cleanupResultText } from "@/features/jobs/job-results"
import { api, ApiError, type MonitorJobRun, type MonitorSnapshot } from "@/lib/api"
import { cn } from "@/lib/utils"

type Response = {
  token: string
  revision: number
  snapshot?: MonitorSnapshot
  error?: string
}
const refreshIntervals = [0, 10, 30, 60, 120] as const
type RefreshInterval = (typeof refreshIntervals)[number]
const panelClass = "min-w-0 rounded-xl border bg-card p-5 shadow-xs"
const number = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 })

function readRefreshInterval(storageKey: string): RefreshInterval {
  try {
    const saved = window.localStorage.getItem(storageKey)
    return refreshIntervals.find((interval) => String(interval) === saved) ?? 0
  } catch {
    return 0
  }
}

function uptime(seconds: number) {
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor(seconds / 3600) % 24
  const minutes = Math.floor(seconds / 60) % 60
  if (days) return `${days} 天 ${hours} 小时 ${minutes} 分钟`
  if (hours) return `${hours} 小时 ${minutes} 分钟`
  if (minutes) return `${minutes} 分钟 ${seconds % 60} 秒`
  return `${seconds} 秒`
}

function memory(bytes: number) {
  return `${number.format(bytes / 1024 ** 2)} MiB`
}

function latency(milliseconds: number) {
  return milliseconds ? `${number.format(milliseconds)} ms` : "<1 ms"
}

export function ServiceMonitor({
  accountID,
  token,
  onExpired,
}: {
  accountID: string
  token: string
  onExpired: (token: string) => void
}) {
  const storageKey = `zelior.monitor.refresh_interval.${accountID}`
  const [revision, setRevision] = useState(0)
  const [refreshInterval, setRefreshInterval] = useState(() => readRefreshInterval(storageKey))
  const [saveFailed, setSaveFailed] = useState(false)
  const [lastResponse, setResponse] = useState<Response>()
  const response = lastResponse?.token === token ? lastResponse : undefined
  const busy = response?.revision !== revision
  const snapshot = response?.snapshot

  useEffect(() => {
    const controller = new AbortController()
    api
      .monitor(token, controller.signal)
      .then((snapshot) => {
        if (!controller.signal.aborted) setResponse({ token, revision, snapshot })
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return
        if (error instanceof ApiError && error.status === 401) onExpired(token)
        else
          setResponse((previous) => ({
            token,
            revision,
            snapshot: previous?.token === token ? previous.snapshot : undefined,
            error:
              error instanceof ApiError ? error.message : "无法读取服务状态。",
          }))
      })
    return () => controller.abort()
  }, [onExpired, revision, token])

  useEffect(() => {
    if (!refreshInterval || busy) return
    let timer: number | undefined
    function schedule() {
      window.clearTimeout(timer)
      if (!document.hidden) {
        timer = window.setTimeout(() => {
          if (!document.hidden) setRevision((value) => value + 1)
        }, refreshInterval * 1_000)
      }
    }
    schedule()
    document.addEventListener("visibilitychange", schedule)
    return () => {
      window.clearTimeout(timer)
      document.removeEventListener("visibilitychange", schedule)
    }
  }, [busy, refreshInterval, revision])

  return (
    <section className="grid min-w-0 gap-4 sm:gap-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">服务监控</h1>
          {snapshot && (
            <p className="text-sm text-muted-foreground">
              检查时间{" "}
              <time dateTime={snapshot.checked_at}>
                {new Date(snapshot.checked_at).toLocaleString()}
              </time>
            </p>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <label className="flex items-center gap-2 text-sm">
            自动刷新
            <select
              className="h-9 rounded-md border border-input bg-background px-3"
              value={refreshInterval}
              onChange={(event) => {
                const value = event.currentTarget.value
                const interval = refreshIntervals.find((seconds) => String(seconds) === value)
                if (interval === undefined) return
                setRefreshInterval(interval)
                try {
                  window.localStorage.setItem(storageKey, value)
                  setSaveFailed(false)
                } catch {
                  setSaveFailed(true)
                }
              }}
            >
              {refreshIntervals.map((seconds) => (
                <option key={seconds} value={seconds}>
                  {seconds ? `每 ${seconds} 秒` : "关闭"}
                </option>
              ))}
            </select>
          </label>
          <Button
            variant="outline"
            size="lg"
            disabled={busy}
            onClick={() => setRevision((value) => value + 1)}
          >
            {busy ? "检查中" : "刷新状态"}{" "}
            <RefreshCw
              className={cn(busy && "motion-safe:animate-spin")}
              aria-hidden="true"
            />
          </Button>
        </div>
      </div>

      {saveFailed && (
        <p role="alert" className="text-sm text-destructive">
          当前浏览器无法保存刷新设置，本次选择仅在当前页面有效。
        </p>
      )}
      {response?.error && (
        <p
          role="alert"
          className="rounded-md border p-4 text-sm text-destructive"
        >
          {response.error}
          {snapshot && " 当前显示上次成功检查的数据。"}
        </p>
      )}
      {busy && !snapshot && (
        <div
          aria-label="正在检查服务"
          role="status"
          className="grid gap-4 md:grid-cols-3"
        >
          <Skeleton className="h-44" />
          <Skeleton className="h-44" />
          <Skeleton className="h-44" />
        </div>
      )}
      {snapshot && (
        <div
          className="grid min-w-0 gap-4 md:grid-cols-2 xl:grid-cols-3"
          aria-busy={busy}
        >
          <Panel
            title="应用进程"
            icon={Server}
            healthy={snapshot.status === "HEALTHY"}
            warning="依赖异常"
            fields={[
              ["应用版本", snapshot.version],
              ["Go 版本", snapshot.go_version],
              ["运行时长", uptime(snapshot.uptime_seconds)],
              ["启动时间", new Date(snapshot.started_at).toLocaleString()],
              ["已分配堆内存", memory(snapshot.memory.heap_allocated_bytes)],
              ["Go 运行时内存", memory(snapshot.memory.runtime_bytes)],
              ["Goroutine", number.format(snapshot.memory.goroutines)],
            ]}
          />
          <Panel
            title="PostgreSQL"
            icon={Database}
            healthy={snapshot.postgresql.available}
            warning="连接异常"
            fields={[
              ["探测耗时", latency(snapshot.postgresql.latency_ms)],
              ["打开连接", snapshot.postgresql.open_connections],
              ["使用中", snapshot.postgresql.in_use],
              ["空闲", snapshot.postgresql.idle],
              ["连接上限", snapshot.postgresql.max_open_connections || "不限"],
              ["累计等待次数", number.format(snapshot.postgresql.wait_count)],
              [
                "累计等待耗时",
                `${number.format(snapshot.postgresql.wait_duration_ms)} ms`,
              ],
            ]}
          />
          <Panel
            title="Redis"
            icon={Layers}
            healthy={snapshot.redis.available}
            warning="连接异常"
            fields={[["探测耗时", latency(snapshot.redis.latency_ms)]]}
          />
          {snapshot.cache_jobs && (
            <section className={panelClass}>
              <h2 className="mb-3 flex items-center gap-2 font-semibold">
                <ListChecks className="size-4 text-muted-foreground" aria-hidden="true" />
                缓存任务
              </h2>
              <dl className="divide-y text-sm">
                <CacheJobResult label="启动预热" run={snapshot.cache_jobs.warmup} />
                <CacheJobResult label="最近一轮同步" run={snapshot.cache_jobs.sync} />
              </dl>
              {snapshot.cache_jobs.queue ? (
                <dl className="mt-3 grid grid-cols-3 gap-2 border-t pt-3 text-sm">
                  <CacheQueueCount label="待同步参数" count={snapshot.cache_jobs.queue.parameters} />
                  <CacheQueueCount label="待同步字典" count={snapshot.cache_jobs.queue.dictionaries} />
                  <CacheQueueCount label="其中等待重试" count={snapshot.cache_jobs.queue.waiting_retry} />
                </dl>
              ) : (
                <p className="mt-3 border-t pt-3 text-sm text-muted-foreground">
                  暂时无法读取同步队列。
                </p>
              )}
            </section>
          )}
          {!!snapshot.audit_cleanup?.length && (
            <Panel
              title="审计日志清理"
              icon={Clock}
              fields={snapshot.audit_cleanup.map((run) => [
                run.name,
                <span className="flex flex-col">
                  <span>{run.retention_days ? cleanupResultText(run) : "清理已关闭"}</span>
                  {run.last_run_at && (
                    <time className="text-xs text-muted-foreground" dateTime={run.last_run_at}>
                      {new Date(run.last_run_at).toLocaleString()}
                    </time>
                  )}
                </span>,
              ])}
            />
          )}
        </div>
      )}
    </section>
  )
}

function CacheQueueCount({ label, count }: { label: string; count: number }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="mt-1 font-medium tabular-nums">{number.format(count)}</dd>
    </div>
  )
}

const cacheJobStatuses = {
  SUCCEEDED: { label: "成功", className: "text-emerald-700 dark:text-emerald-300" },
  FAILED: { label: "失败", className: "text-destructive" },
  SKIPPED: { label: "依赖未就绪", className: "text-amber-700 dark:text-amber-300" },
} satisfies Record<MonitorJobRun["status"], { label: string; className: string }>

function CacheJobResult({ label, run }: { label: string; run: MonitorJobRun | null }) {
  const status = run ? cacheJobStatuses[run.status] : undefined
  return (
    <div className="flex flex-wrap items-start justify-between gap-2 py-2.5 last:pb-0">
      <dt className="shrink-0 text-muted-foreground">{label}</dt>
      <dd className="text-right">
        <span className={cn("font-medium", status?.className)}>
          {status?.label ?? "等待首轮完成"}
        </span>
        {run && (
          <div className="mt-1 text-xs text-muted-foreground tabular-nums">
            <time dateTime={run.finished_at}>
              {new Date(run.finished_at).toLocaleString()}
            </time>
            {" · "}
            {latency(run.duration_ms)}
          </div>
        )}
      </dd>
    </div>
  )
}

function Panel({
  title,
  icon: Icon,
  healthy,
  warning,
  fields,
}: {
  title: string
  icon: typeof Server
  healthy?: boolean
  warning?: string
  fields: [string, ReactNode][]
}) {
  return (
    <section className={panelClass}>
      <div className="mb-3 flex items-center justify-between gap-3">
        <h2 className="flex items-center gap-2 font-semibold">
          <Icon className="size-4 text-muted-foreground" aria-hidden="true" />
          {title}
        </h2>
        {healthy !== undefined && <span
          className={cn(
            "flex shrink-0 items-center gap-1.5 rounded-md border px-2 py-0.5 text-xs font-medium",
            healthy
              ? "border-emerald-300/80 bg-emerald-100/65 text-emerald-800 dark:border-emerald-500/25 dark:bg-emerald-950/55 dark:text-emerald-300"
              : "border-destructive/25 bg-destructive/10 text-destructive"
          )}
        >
          <span
            className="size-1.5 rounded-full bg-current"
            aria-hidden="true"
          />
          {healthy ? "正常" : warning}
        </span>}
      </div>
      <dl className="divide-y text-sm">
        {fields.map(([label, value]) => (
          <div
            key={label}
            className="flex justify-between gap-3 py-2.5 last:pb-0"
          >
            <dt className="shrink-0 text-muted-foreground">{label}</dt>
            <dd className="min-w-0 text-right font-medium break-words tabular-nums">
              {value}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
