import { useCallback } from "react"
import { ArrowLeft } from "lucide-react"

import { AdminList, ListSearch } from "@/components/shared/admin-list"
import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"
import { useAuditList } from "@/features/audit/use-audit-list"
import { api } from "@/lib/api"
import { jobDate, jobRunReason, jobRunSources, jobRunStatuses } from "./job-results"

const initialFilters = { source: "", status: "" }
const sourceOptions = Object.entries(jobRunSources).map(([value, label]) => ({ value, label }))
const statusOptions = Object.entries(jobRunStatuses).map(([value, label]) => ({ value, label }))

export function JobRuns({
  id,
  name,
  token,
  onExpired,
}: {
  id: string
  name?: string
  token: string
  onExpired: (token: string) => void
}) {
  const load = useCallback(
    (accessToken: string, params: URLSearchParams, signal: AbortSignal) =>
      api.jobRuns(accessToken, id, params, signal),
    [id],
  )
  const { list, applyFilters, filters } = useAuditList(token, initialFilters, load, onExpired)

  return (
    <div className="grid gap-4">
      <Button asChild variant="outline" size="sm" className="justify-self-start">
        <PageLink href="/jobs"><ArrowLeft /> 返回任务管理</PageLink>
      </Button>
      <AdminList
        title="任务执行日志"
        description={name ?? `任务 #${id}`}
        entity="执行日志"
        {...list}
        empty="没有符合条件的执行记录。"
        rowKey={(row) => row.id}
        search={
          <ListSearch
            values={filters}
            fields={[
              { name: "source", label: "触发方式", options: sourceOptions },
              { name: "status", label: "执行结果", options: statusOptions },
            ]}
            onSearch={(fields) => applyFilters({
              source: String(fields.get("source") ?? ""),
              status: String(fields.get("status") ?? ""),
            })}
            onReset={() => applyFilters(initialFilters)}
          />
        }
        columns={[
          { id: "started_at", title: "开始时间", render: (row) => jobDate(row.started_at) },
          { id: "finished_at", title: "结束时间", render: (row) => jobDate(row.finished_at) },
          { id: "source", title: "触发方式", render: (row) => jobRunSources[row.source] },
          { id: "actor", title: "执行人", render: (row) => row.actor_username ?? (row.actor_id ? `账号 #${row.actor_id}` : "系统") },
          { id: "status", title: "结果", render: (row) => jobRunStatuses[row.status] },
          { id: "duration", title: "耗时", render: (row) => `${row.duration_ms} ms` },
          { id: "deleted", title: "删除条数", render: (row) => row.deleted_rows },
          { id: "reason", title: "说明", render: jobRunReason },
        ]}
      />
    </div>
  )
}
