import { useEffect, useState } from "react"
import { PageHeader } from "@/components/shared/page-header"
import { ArrowLeft, Info, ShieldUser } from "lucide-react"
import { Tabs } from "radix-ui"

import { StatusBadge } from "@/components/shared/admin-list"
import { Button } from "@/components/ui/button"
import { api, ApiError, type Role } from "@/lib/api"
import { RolePermissions } from "./role-permissions"

type Props = {
  id: string
  token: string
  summary?: Role
  canRead: boolean
  canGrant: boolean
  permissions: boolean
  onTab: (permissions: boolean) => void
  onBack: () => void
  onExpired: (token: string) => void
  onSaved: () => void
}

export function RoleDetails({
  id,
  token,
  summary,
  canRead,
  canGrant,
  permissions,
  onTab,
  onBack,
  onExpired,
  onSaved,
}: Props) {
  const [role, setRole] = useState<Role>()
  const [error, setError] = useState("")
  const [revision, setRevision] = useState(0)
  useEffect(() => {
    if (!canRead) return
    const controller = new AbortController()
    api
      .role(token, id, controller.signal)
      .then((data) => {
        if (!controller.signal.aborted) setRole(data)
      })
      .catch((e: unknown) => {
        if (controller.signal.aborted) return
        if (e instanceof ApiError && e.status === 401) onExpired(token)
        else setError(e instanceof ApiError ? e.message : "无法读取角色详情。")
      })
    return () => controller.abort()
  }, [canRead, id, token, onExpired, revision])
  const target = canRead ? role : summary
  const builtin = target?.code === "SUPER_ADMIN"
  const showGrantTab =
    canGrant && (!canRead || (!builtin && !target?.outside_scope))
  const showPermissions = showGrantTab && (permissions || !canRead)
  const tabStyle =
    "rounded-sm px-2.5 py-1 text-sm text-muted-foreground hover:text-foreground data-[state=active]:bg-card data-[state=active]:text-card-foreground data-[state=active]:shadow-xs"
  return (
    <section data-role-details="" className="flex min-h-0 flex-1 flex-col">
      <PageHeader
        className="border-b bg-card px-4 py-3"
        title={
          <>
            <ShieldUser />
            角色详情
          </>
        }
        description={target?.name ?? (canRead ? "" : "角色 #" + id)}
        actions={[
          { label: "返回角色列表", icon: <ArrowLeft />, onClick: onBack },
        ]}
      />
      <Tabs.Root
        activationMode="manual"
        value={showPermissions ? "permissions" : "detail"}
        onValueChange={(v) => onTab(v === "permissions")}
        className="m-3 flex min-h-0 flex-col overflow-hidden rounded-lg border bg-card text-card-foreground sm:m-4"
      >
        <Tabs.List
          aria-label="角色信息"
          className="flex shrink-0 gap-1 border-b bg-muted p-1"
        >
          {canRead && (
            <Tabs.Trigger className={tabStyle} value="detail">
              详情
            </Tabs.Trigger>
          )}
          {showGrantTab && (
            <Tabs.Trigger className={tabStyle} value="permissions">
              权限设置
            </Tabs.Trigger>
          )}
        </Tabs.List>
        {error ? (
          <div className="grid justify-items-start gap-3 p-4">
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
            <Button
              variant="outline"
              onClick={() => {
                setError("")
                setRevision((v) => v + 1)
              }}
            >
              重试
            </Button>
          </div>
        ) : canRead && !role ? (
          <p role="status" className="p-4 text-sm">
            正在读取角色详情…
          </p>
        ) : (
          <>
            {canRead && role && (
              <Tabs.Content
                value="detail"
                className="min-h-0 overflow-y-auto overscroll-contain text-sm"
              >
                <h2 className="px-4 pt-4 pb-2 font-semibold">角色信息</h2>
                <dl className="divide-y">
                  {[
                    { label: "角色名称", value: role.name },
                    { label: "角色编码", value: role.code },
                    { label: "类型", value: builtin ? "系统保留" : "普通角色" },
                    {
                      label: "控制台",
                      value: role.disallow_console
                        ? "禁止访问"
                        : builtin
                          ? "全部权限"
                          : "按权限访问",
                    },
                    {
                      label: "状态",
                      value: <StatusBadge status={role.status} />,
                    },
                    {
                      label: "创建时间",
                      value: new Date(role.created_at).toLocaleString(),
                    },
                    {
                      label: "更新时间",
                      value: new Date(role.updated_at).toLocaleString(),
                    },
                  ].map(({ label, value }) => (
                    <div
                      key={label}
                      className="grid grid-cols-[5rem_minmax(0,1fr)] gap-2 px-4 py-4 sm:grid-cols-[10rem_minmax(0,1fr)]"
                    >
                      <dt className="text-muted-foreground">{label}</dt>
                      <dd className="wrap-anywhere">{value}</dd>
                    </div>
                  ))}
                </dl>
              </Tabs.Content>
            )}
            {showGrantTab && (
              <Tabs.Content
                value="permissions"
                className="flex min-h-0 flex-col data-[state=inactive]:hidden"
              >
                {builtin ? (
                  <div
                    className="m-4 flex gap-2 rounded-md bg-muted p-3 text-sm"
                    role="status"
                  >
                    <Info className="size-4 shrink-0" />
                    超级管理员拥有全部管理权限，系统保留角色不支持修改权限。
                  </div>
                ) : (
                  <RolePermissions
                    id={id}
                    token={token}
                    onExpired={onExpired}
                    onSaved={(updated) => {
                      setRole(updated)
                      onSaved()
                    }}
                  />
                )}
              </Tabs.Content>
            )}
          </>
        )}
      </Tabs.Root>
    </section>
  )
}
