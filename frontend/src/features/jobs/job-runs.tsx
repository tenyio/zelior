import { useCallback } from "react"
import { ArrowLeft } from "lucide-react"

import { AdminList, ListSearch } from "@/components/shared/admin-list"
import { StatusLabel } from "@/components/shared/status-label"
import { useAuditList } from "@/features/audit/use-audit-list"
import { api } from "@/lib/api"
import {
  jobDate,
  jobRunReason,
  jobRunSources,
  jobRunStatuses,
} from "./job-results"

const initialFilters = { source: "", status: "" }
const sourceOptions = Object.entries(jobRunSources).map(([value, label]) => ({
  value,
  label,
}))
const statusOptions = Object.entries(jobRunStatuses).map(([value, label]) => ({
  value,
  label,
}))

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
    [id]
  )
  const { list, applyFilters, filters } = useAuditList(
    token,
    initialFilters,
    load,
    onExpired
  )

  return (
    <AdminList
      headerActions={[
        { label: "返回任务管理", icon: <ArrowLeft />, href: "/console/jobs" },
      ]}
      title="任务执行日志"
      description={`${name ?? "任务 #" + id} · UTC+08:00`}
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
          onSearch={(fields) =>
            applyFilters({
              source: String(fields.get("source") ?? ""),
              status: String(fields.get("status") ?? ""),
            })
          }
          onReset={() => applyFilters(initialFilters)}
        />
      }
      columns={[
        {
          id: "started_at",
          title: "开始时间",
          render: (row) => jobDate(row.started_at),
        },
        {
          id: "finished_at",
          title: "结束时间",
          render: (row) => jobDate(row.finished_at),
        },
        {
          id: "source",
          title: "触发方式",
          render: (row) => jobRunSources[row.source],
        },
        {
          id: "actor",
          title: "执行人",
          render: (row) =>
            row.actor_username ??
            (row.actor_id ? `账号 #${row.actor_id}` : "系统"),
        },
        {
          id: "status",
          title: "结果",
          render: (row) => (
            <StatusLabel
              tone={
                row.status === "SUCCEEDED"
                  ? "success"
                  : row.status === "FAILED"
                    ? "failure"
                    : "neutral"
              }
            >
              {jobRunStatuses[row.status]}
            </StatusLabel>
          ),
        },
        {
          id: "duration",
          title: "耗时",
          className: "tabular-nums",
          render: (row) => `${row.duration_ms} ms`,
        },
        { id: "deleted", title: "删除条数", render: (row) => row.deleted_rows },
        { id: "reason", title: "说明", render: jobRunReason },
      ]}
    />
  )
}
