import { useState } from "react"

import { AdminList, ListSearch } from "@/components/admin-list"
import { AuditResult } from "@/components/audit-result"
import { RecordDetails } from "@/components/record-dialog"
import { useAuditList } from "@/hooks/use-audit-list"
import { api, type OperationLog } from "@/lib/api"
import { operationLabels } from "@/lib/operation-labels"

const initialFilters = {
  actor: "",
  operation_code: "",
  result: "",
  request_id: "",
  from: "",
  to: "",
}
const targets: Record<string, string> = {
  USER: "用户",
  ROLE: "角色",
  MENU: "菜单",
  DEPARTMENT: "部门",
}

function actorName(log: OperationLog) {
  return log.actor_username ?? `账号 ID ${log.actor_id}`
}

function targetName(log: OperationLog) {
  const type = targets[log.target_type] ?? log.target_type
  return log.target_id ? `${type} #${log.target_id}` : type
}

export function OperationLogs({
  token,
  can,
  onExpired,
}: {
  token: string
  can: (permission: string) => boolean
  onExpired: (token: string) => void
}) {
  const [selected, setSelected] = useState<string>()
  const { list, applyFilters } = useAuditList(
    token,
    initialFilters,
    api.operationLogs,
    onExpired
  )

  return (
    <AdminList
      title="操作日志"
      description="查看用户、角色和菜单操作的审计记录。"
      entity="操作日志"
      {...list}
      empty="没有符合条件的操作日志。"
      rowKey={(log) => log.id}
      search={
        <ListSearch
          disabled={!!selected}
          fields={[
            {
              name: "actor",
              label: "操作者",
              placeholder: "搜索账号或用户 ID",
              maxLength: 64,
            },
            {
              name: "operation_code",
              label: "操作类型",
              options: Object.entries(operationLabels).map(
                ([value, label]) => ({
                  value,
                  label,
                })
              ),
            },
            {
              name: "result",
              label: "结果",
              options: [
                { value: "SUCCESS", label: "成功" },
                { value: "FAILURE", label: "失败" },
              ],
            },
            {
              name: "request_id",
              label: "请求 ID",
              placeholder: "请求 ID",
              maxLength: 128,
            },
            { name: "from", label: "开始日期", date: true },
            { name: "to", label: "结束日期", date: true },
          ]}
          onSearch={(fields) =>
            applyFilters({
              actor: String(fields.get("actor") ?? "").trim(),
              operation_code: String(fields.get("operation_code") ?? ""),
              result: String(fields.get("result") ?? ""),
              request_id: String(fields.get("request_id") ?? "").trim(),
              from: String(fields.get("from") ?? ""),
              to: String(fields.get("to") ?? ""),
            })
          }
          onReset={() => applyFilters(initialFilters)}
        />
      }
      columns={[
        {
          id: "created_at",
          title: "操作时间",
          render: (log) => new Date(log.created_at).toLocaleString(),
        },
        { id: "actor", title: "操作者", render: actorName },
        {
          id: "operation_code",
          title: "操作",
          render: (log) =>
            operationLabels[log.operation_code] ?? log.operation_code,
        },
        { id: "target", title: "目标", render: targetName },
        {
          id: "result",
          title: "结果",
          render: (log) => <AuditResult result={log.result} />,
        },
        {
          id: "duration",
          title: "耗时",
          render: (log) => `${log.duration_ms} ms`,
        },
      ]}
      rowActions={
        can("system:operation-log:read")
          ? (log) => ({
              label: `日志 ${log.id}`,
              onView: () => setSelected(log.id),
            })
          : undefined
      }
      editor={
        selected && (
          <RecordDetails
            key={selected}
            title="操作日志详情"
            id={selected}
            token={token}
            load={api.operationLog}
            onExpired={onExpired}
            onClose={() => setSelected(undefined)}
            fields={(log) => [
              {
                label: "操作时间",
                value: new Date(log.created_at).toLocaleString(),
              },
              { label: "操作者", value: actorName(log) },
              { label: "操作者 ID", value: log.actor_id },
              { label: "操作码", value: log.operation_code },
              { label: "目标", value: targetName(log) },
              { label: "结果", value: <AuditResult result={log.result} /> },
              { label: "错误码", value: log.error_code ?? "—" },
              { label: "耗时", value: `${log.duration_ms} ms` },
              { label: "请求 ID", value: <code>{log.request_id || "—"}</code> },
            ]}
          />
        )
      }
    />
  )
}
