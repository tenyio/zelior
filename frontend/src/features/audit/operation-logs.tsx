import { AdminList, ListSearch } from "@/components/shared/admin-list"
import { LogNavigation } from "./log-navigation"
import { AuditResult } from "./audit-result"
import { RecordDetails } from "@/components/shared/record-dialog"
import { useAuditList } from "./use-audit-list"
import { api, type OperationLog } from "@/lib/api"
import { operationLabels } from "@/lib/operation-labels"
import { operationLogDetailParam } from "./operation-log-location"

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
  PARAMETER: "参数",
  CONFIG: "系统设置",
  UPLOAD_DEFAULTS: "附件设置",
  NOTIFIER: "通知渠道",
  NOTIFIER_TEST_REQUEST: "通知测试",
  DICT_TYPE: "字典",
  DICT_ITEM: "字典明细",
  JOB: "定时任务",
  OPEN_APPLICATION: "开放应用",
  OPEN_CLIENT: "开放客户端",
  OPEN_GRANT: "授权会话",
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
  const { list, applyFilters, filters, params, update } = useAuditList(
    token,
    initialFilters,
    api.operationLogs,
    onExpired
  )
  const detail = params.get(operationLogDetailParam)
  const canReadDetails = can("system:operation-log:read")
  const selected =
    canReadDetails && detail && /^[1-9][0-9]{0,18}$/.test(detail)
      ? detail
      : undefined

  return (
    <AdminList
      title="日志管理"
      navigation={<LogNavigation active="operation-logs" can={can} />}
      entity="操作日志"
      {...list}
      empty="没有符合条件的操作日志。"
      rowKey={(log) => log.id}
      search={
        <ListSearch
          primaryCount={3}
          values={filters}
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
          render: (log) => (
            <time className="tabular-nums" dateTime={log.created_at}>
              {new Date(log.created_at).toLocaleString()}
            </time>
          ),
        },
        { id: "actor", title: "操作者", render: actorName },
        {
          id: "operation_code",
          title: "操作",
          className: "font-medium",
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
          className: "tabular-nums text-muted-foreground",
          render: (log) => `${log.duration_ms} ms`,
        },
      ]}
      rowActions={
        canReadDetails
          ? (log) => ({
              label: `日志 ${log.id}`,
              onView: () => update({ [operationLogDetailParam]: log.id }),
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
            onClose={() => update({ [operationLogDetailParam]: "" }, true)}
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
