import { useEffect, useState, type FormEvent } from "react"
import { History, Play } from "lucide-react"

import { AdminList, StatusBadge } from "@/components/shared/admin-list"
import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { useDefaultPageSize } from "@/hooks/use-default-page-size"
import { api, ApiError, mutationFailure, type ScheduledJob } from "@/lib/api"
import { navigateToPage, usePageSearch } from "@/lib/page-location"
import { cleanupResultText, jobDate, jobRunReason } from "./job-results"
import { JobRuns } from "./job-runs"

export function Jobs({
  token,
  can,
  onExpired,
}: {
  token: string
  can: (permission: string) => boolean
  onExpired: (token: string) => void
}) {
  const [revision, setRevision] = useState(0)
  const [response, setResponse] = useState<{ revision: number; rows?: ScheduledJob[]; error?: string }>()
  const [page, setPage] = useState(1)
  const defaultPageSize = useDefaultPageSize()
  const [pageSize, setPageSize] = useState(defaultPageSize)
  const [editing, setEditing] = useState<ScheduledJob>()
  const [running, setRunning] = useState<ScheduledJob>()
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<{ message: string; stale: boolean }>()
  const [notice, setNotice] = useState("")
  const search = usePageSearch()
  const runLogID = new URLSearchParams(search).get("runs")
  const canEdit = can("system:job:update")
  const canRun = can("system:job:run")
  const canReadRuns = can("system:job:log:list")

  useEffect(() => {
    const controller = new AbortController()
    api.jobs(token, controller.signal).then((rows) => {
      if (!controller.signal.aborted) setResponse({ revision, rows })
    }).catch((reason: unknown) => {
      if (controller.signal.aborted) return
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else setResponse({ revision, error: reason instanceof ApiError ? reason.message : "无法读取任务。" })
    })
    return () => controller.abort()
  }, [onExpired, revision, token])

  function close() {
    if (failure?.stale) setRevision((value) => value + 1)
    setEditing(undefined)
    setRunning(undefined)
    setFailure(undefined)
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!editing || busy || failure?.stale) return
    const form = new FormData(event.currentTarget)
    setBusy(true)
    setFailure(undefined)
    setNotice("")
    try {
      await api.updateJob(token, editing.id, {
        cron: String(form.get("cron") ?? "").trim(),
        enabled: form.get("enabled") === "true",
        version: editing.version,
      })
      close()
      setNotice("任务配置已保存。")
      setRevision((value) => value + 1)
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else setFailure(mutationFailure(reason))
    } finally {
      setBusy(false)
    }
  }

  async function runOnce() {
    if (!running || busy || failure?.stale) return
    setBusy(true)
    setFailure(undefined)
    setNotice("")
    try {
      const run = await api.runJob(token, running.id)
      setRevision((value) => value + 1)
      if (run.status === "SUCCEEDED") {
        setNotice(`${running.name}已完成，删除 ${run.deleted_rows} 条过期日志。`)
        close()
      } else {
        setFailure({ message: jobRunReason(run), stale: true })
      }
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else if (reason instanceof ApiError && reason.status < 500) {
        setFailure({ message: reason.message, stale: reason.status === 404 })
      } else {
        setFailure({ message: "无法确认执行结果，请关闭弹窗后查看执行日志。", stale: true })
      }
    } finally {
      setBusy(false)
    }
  }

  const current = response?.revision === revision ? response : undefined
  const rows = current?.rows
  const currentPage = Math.min(page, Math.max(1, Math.ceil((rows?.length ?? 0) / pageSize)))

  if (canReadRuns && runLogID && /^[1-9][0-9]{0,18}$/.test(runLogID)) {
    return <JobRuns
      key={runLogID}
      id={runLogID}
      name={rows?.find((row) => row.id === runLogID)?.name}
      token={token}
      onExpired={onExpired}
    />
  }

  return (
    <AdminList
      title="任务管理"
      description="Cron 和列表时间使用 UTC+08:00。"
      entity="任务"
      empty="暂无定时任务。"
      rowKey={(row) => row.id}
      result={rows && {
        data: rows.slice((currentPage - 1) * pageSize, currentPage * pageSize),
        total: rows.length,
        page: currentPage,
        page_size: pageSize,
      }}
      loading={!current}
      error={current?.error}
      notice={notice}
      batch={{
        token,
        onExpired,
        setNotice,
        resource: "jobs",
        record: (row) => row,
        status: canEdit,
      }}
      onRefresh={() => setRevision((value) => value + 1)}
      onPageChange={setPage}
      onPageSizeChange={(size) => {
        setPageSize(size)
        setPage(1)
      }}
      columns={[
        { id: "name", title: "任务名称", render: (row) => row.name },
        { id: "cron", title: "Cron", render: (row) => <code>{row.cron}</code> },
        { id: "enabled", title: "状态", render: (row) => <StatusBadge status={row.enabled ? "ENABLED" : "DISABLED"} /> },
        { id: "retention", title: "保留期限", render: (row) => row.retention_days ? `${row.retention_days} 天` : "清理已关闭" },
        { id: "next_run_at", title: "下次执行", render: (row) => jobDate(row.next_run_at) },
        { id: "last_run_at", title: "上次执行", render: (row) => jobDate(row.last_run_at) },
        { id: "last_status", title: "最近结果", render: cleanupResultText },
      ]}
      rowActions={canEdit || canRun || canReadRuns ? (row) => ({
        label: row.name,
        onEdit: canEdit ? () => setEditing(row) : undefined,
        actions: [
          ...(canRun ? [{
            label: "执行一次",
            icon: <Play />,
            onSelect: () => setRunning(row),
          }] : []),
          ...(canReadRuns ? [{
            label: "执行日志",
            icon: <History />,
            onSelect: () => navigateToPage(`/console/jobs?runs=${row.id}`),
          }] : []),
        ],
      }) : undefined}
      editor={running ? (
        <RecordDialog
          title="执行一次"
          description={running.retention_days
            ? `立即执行「${running.name}」，删除超过 ${running.retention_days} 天的日志，最多 1,000 条。Cron 计划保持原样。`
            : `「${running.name}」的保留天数为 0，本次将记录为跳过。`}
          busy={busy}
          onClose={close}
        >
          {failure && <p role="alert" className="text-sm text-destructive">{failure.message}</p>}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" disabled={busy} onClick={close}>
              {failure?.stale ? "关闭" : "取消"}
            </Button>
            {!failure?.stale && <Button type="button" disabled={busy} onClick={runOnce}>
              {busy ? "执行中…" : "确认执行"}
            </Button>}
          </div>
        </RecordDialog>
      ) : editing && (
        <RecordDialog title="编辑任务" description={editing.name} busy={busy} onClose={close}>
          <RecordForm busy={busy} submitDisabled={failure?.stale} onCancel={close} onSubmit={save}>
            <label className="grid gap-2 text-sm font-medium">
              Cron 表达式
              <Input name="cron" defaultValue={editing.cron} maxLength={100} required className="font-mono" />
              <span className="font-normal text-muted-foreground">
                按分钟、小时、日、月、星期填写。0 3 * * * 表示每天凌晨 3 点执行。
              </span>
            </label>
            <label className="grid gap-2 text-sm font-medium">
              状态
              <select name="enabled" defaultValue={String(editing.enabled)} className="h-9 rounded-md border border-input bg-background px-3">
                <option value="true">启用</option>
                <option value="false">停用</option>
              </select>
            </label>
            {failure && <p role="alert" className="text-sm text-destructive">{failure.message}</p>}
          </RecordForm>
        </RecordDialog>
      )}
    />
  )
}
