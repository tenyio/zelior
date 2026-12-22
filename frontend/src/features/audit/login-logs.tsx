import { useState } from "react"

import { AdminList, ListSearch } from "@/components/shared/admin-list"
import { LogNavigation } from "./log-navigation"
import { AuditResult } from "./audit-result"
import { RecordDetails } from "@/components/shared/record-dialog"
import { useAuditList } from "./use-audit-list"
import { api, type LoginLog } from "@/lib/api"

const initialFilters = {
  username: "",
  ip_address: "",
  result: "",
  request_id: "",
  from: "",
  to: "",
}
const reasons: Record<string, string> = {
  UNKNOWN_ACCOUNT: "账号不存在",
  SMS_UNAVAILABLE: "短信登录未开放",
  INVALID_PHONE: "手机号格式错误",
  INVALID_SMS_CODE: "短信验证码无效或已过期",
  WRONG_PASSWORD: "密码错误",
  ACTIVATION_REQUIRED: "账号待激活",
  ACCOUNT_DISABLED: "账号已停用",
  RATE_LIMITED: "触发登录限流",
  SERVICE_UNAVAILABLE: "认证服务暂不可用",
}

function reasonLabel(log: LoginLog) {
  return log.reason ? (reasons[log.reason] ?? log.reason) : "—"
}

export function LoginLogs({
  token,
  can,
  onExpired,
}: {
  token: string
  can: (permission: string) => boolean
  onExpired: (token: string) => void
}) {
  const [selected, setSelected] = useState<string>()
  const { list, applyFilters, filters } = useAuditList(
    token,
    initialFilters,
    api.loginLogs,
    onExpired
  )

  return (
    <AdminList
      title="日志管理"
      navigation={<LogNavigation active="login-logs" can={can} />}
      entity="登录日志"
      {...list}
      empty="没有符合条件的登录日志。"
      rowKey={(log) => log.id}
      search={
        <ListSearch
          primaryCount={3}
          values={filters}
          disabled={!!selected}
          fields={[
            {
              name: "username",
              label: "登录账号",
              placeholder: "搜索登录账号",
              maxLength: 64,
            },
            {
              name: "ip_address",
              label: "来源 IP",
              placeholder: "完整来源 IP",
              maxLength: 45,
            },
            {
              name: "result",
              label: "结果",
              options: [
                { value: "SUCCESS", label: "成功" },
                { value: "FAILURE", label: "失败" },
                { value: "RATE_LIMITED", label: "限流" },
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
              username: String(fields.get("username") ?? "").trim(),
              ip_address: String(fields.get("ip_address") ?? "").trim(),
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
          title: "登录时间",
          render: (log) => (
            <time className="tabular-nums" dateTime={log.created_at}>
              {new Date(log.created_at).toLocaleString()}
            </time>
          ),
        },
        { id: "username", title: "账号", render: (log) => log.username },
        {
          id: "ip_address",
          title: "来源 IP",
          className: "font-mono text-xs",
          render: (log) => log.ip_address ?? "—",
        },
        {
          id: "result",
          title: "结果",
          render: (log) => <AuditResult result={log.result} />,
        },
        { id: "reason", title: "原因", render: reasonLabel },
        {
          id: "duration",
          title: "耗时",
          className: "tabular-nums text-muted-foreground",
          render: (log) => `${log.duration_ms} ms`,
        },
      ]}
      rowActions={
        can("system:login-log:read")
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
            title="登录日志详情"
            id={selected}
            token={token}
            load={api.loginLog}
            onExpired={onExpired}
            onClose={() => setSelected(undefined)}
            fields={(log) => [
              {
                label: "登录时间",
                value: new Date(log.created_at).toLocaleString(),
              },
              { label: "账号", value: log.username },
              { label: "用户 ID", value: log.user_id ?? "—" },
              { label: "来源 IP", value: log.ip_address ?? "—" },
              { label: "结果", value: <AuditResult result={log.result} /> },
              { label: "原因", value: reasonLabel(log) },
              { label: "耗时", value: `${log.duration_ms} ms` },
              { label: "请求 ID", value: <code>{log.request_id}</code> },
            ]}
          />
        )
      }
    />
  )
}
