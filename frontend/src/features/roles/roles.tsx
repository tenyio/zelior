import { requestPageLeave } from "@/lib/page-location"
import { useEffect, useState, type FormEvent } from "react"
import { useDefaultPageSize } from "@/hooks/use-default-page-size"

import {
  AdminList,
  ListSearch,
  StatusBadge,
} from "@/components/shared/admin-list"
import {
  DeleteRecordDialog,
  RecordDialog,
  RecordForm,
} from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { RoleDetails } from "./role-details"
import { api, ApiError, mutationFailure, type Role } from "@/lib/api"
import { useListQuery, type ListPage } from "@/lib/list-query"

const emptyFilters = { keyword: "", status: "" }
type RoleAction = { kind: "create" } | { kind: "edit" | "delete"; role: Role }

export function Roles({
  token,
  onExpired,
  can,
  onAccessChange,
  permissionRevision,
}: {
  permissionRevision?: string
  token: string
  onExpired: (token: string) => void
  can: (permission: string) => boolean
  onAccessChange: () => void
}) {
  const [filters, setFilters] = useState(emptyFilters)
  const [page, setPage] = useState(1)
  const defaultPageSize = useDefaultPageSize()
  const [pageSize, setPageSize] = useState(defaultPageSize)
  const [revision, setRevision] = useState(0)
  const requestKey = JSON.stringify([
    filters,
    page,
    pageSize,
    revision,
    permissionRevision,
  ])
  const [response, setResponse] = useState<{
    key: string
    result?: ListPage<Role>
    error?: string
  }>()
  const { params, update } = useListQuery()
  const roleID = params.get("role") ?? ""
  const canRead = can("system:role:read")
  const canGrant = can("system:role:grant")
  const [action, setAction] = useState<RoleAction>()
  const editing = action?.kind === "edit" ? action.role : undefined
  const deleting = action?.kind === "delete" ? action.role : undefined
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState<{
    message: string
    stale?: boolean
  }>()
  const [notice, setNotice] = useState("")

  useEffect(() => {
    const controller = new AbortController()
    const params = new URLSearchParams({
      page: String(page),
      page_size: String(pageSize),
    })
    for (const [key, value] of Object.entries(filters)) {
      if (value) params.set(key, value)
    }
    api
      .roles(token, params, controller.signal)
      .then((result) => {
        if (controller.signal.aborted) return
        const lastPage = Math.max(1, Math.ceil(result.total / result.page_size))
        if (page > lastPage) setPage(lastPage)
        else setResponse({ key: requestKey, result })
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else
          setResponse({
            key: requestKey,
            error:
              reason instanceof ApiError
                ? reason.message
                : "无法加载角色列表。",
          })
      })
    return () => controller.abort()
  }, [token, onExpired, filters, page, pageSize, requestKey])

  function search(next: typeof emptyFilters) {
    setFilters(next)
    setPage(1)
    setNotice("")
    setRevision((value) => value + 1)
  }

  function closeForm() {
    setAction(undefined)
    setSaveError(undefined)
  }

  async function save(data?: FormData) {
    if (!action || saving || saveError?.stale) return
    setSaving(true)
    setSaveError(undefined)
    setNotice("")
    try {
      if (action.kind === "delete") {
        await api.deleteRole(token, action.role.id, action.role.version)
        setNotice(`已删除角色「${action.role.name}」。`)
        onAccessChange()
      } else if (data) {
        const name = String(data.get("name") ?? "").trim()
        const status =
          data.get("status") === "DISABLED" ? "DISABLED" : "ENABLED"
        const role =
          action.kind === "edit"
            ? await api.updateRole(token, action.role.id, {
                name,
                status,
                version: action.role.version,
              })
            : await api.createRole(token, {
                disallow_console: data.has("disallow_console"),
                code: String(data.get("code") ?? "").trim(),
                name,
                status,
              })
        setNotice(
          `已${action.kind === "edit" ? "保存" : "新增"}角色「${role.name}」。`
        )
        if (action.kind === "edit" && status !== action.role.status)
          onAccessChange()
      }
      closeForm()
      setRevision((value) => value + 1)
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else setSaveError(mutationFailure(reason))
    } finally {
      setSaving(false)
    }
  }

  function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void save(new FormData(event.currentTarget))
  }

  if (/^[1-9][0-9]{0,18}$/.test(roleID) && (canRead || canGrant)) {
    return (
      <RoleDetails
        key={roleID + ":" + permissionRevision}
        id={roleID}
        token={token}
        summary={response?.result?.data.find((row) => row.id === roleID)}
        canRead={canRead}
        canGrant={canGrant}
        permissions={params.get("tab") === "permissions"}
        onTab={(permissions) =>
          requestPageLeave(() =>
            update({ tab: permissions ? "permissions" : "" }, true)
          )
        }
        onBack={() => update({ role: "", tab: "" })}
        onExpired={onExpired}
        onSaved={() => {
          setNotice("")
          setRevision((value) => value + 1)
          onAccessChange()
        }}
      />
    )
  }

  const feedback = saveError && (
    <div className="grid gap-2">
      <p role="alert" className="text-sm text-destructive">
        {saveError.message}
      </p>
      {saveError.stale && (
        <Button
          type="button"
          variant="outline"
          className="justify-self-start"
          onClick={() =>
            requestPageLeave(() => {
              closeForm()
              setRevision((value) => value + 1)
            })
          }
        >
          刷新列表
        </Button>
      )}
    </div>
  )

  return (
    <AdminList
      title="角色管理"
      entity="角色"
      result={response?.key === requestKey ? response.result : undefined}
      error={response?.key === requestKey ? response.error : undefined}
      loading={response?.key !== requestKey}
      notice={notice}
      empty="没有符合条件的角色。"
      rowKey={(row) => row.id}
      batch={{
        token,
        onExpired,
        setNotice,
        resource: "roles",
        record: (row) => row,
        status: can("system:role:update"),
        delete: can("system:role:delete"),
        selectable: (row) => !row.outside_scope && row.code !== "SUPER_ADMIN",
        onAccessChange,
      }}
      onRefresh={() => setRevision((value) => value + 1)}
      onPageChange={setPage}
      onPageSizeChange={(size) => {
        setPageSize(size)
        setPage(1)
      }}
      onCreate={
        can("system:role:create")
          ? () => setAction({ kind: "create" })
          : undefined
      }
      search={
        <ListSearch
          values={filters}
          disabled={!!action}
          fields={[
            {
              name: "keyword",
              label: "关键词",
              placeholder: "搜索编码或名称",
              maxLength: 100,
            },
          ]}
          status
          onSearch={(fields) =>
            search({
              keyword: String(fields.get("keyword") ?? "").trim(),
              status: String(fields.get("status") ?? ""),
            })
          }
          onReset={() => search(emptyFilters)}
        />
      }
      columns={[
        {
          id: "code",
          title: "角色编码",
          render: (row) => <span className="font-mono">{row.code}</span>,
        },
        {
          id: "name",
          title: "角色名称",
          render: (row) =>
            canRead ||
            (canGrant && !row.outside_scope && row.code !== "SUPER_ADMIN") ? (
              <button
                className="cursor-pointer text-left font-medium hover:underline"
                onClick={() =>
                  update({ role: row.id, tab: canRead ? "" : "permissions" })
                }
              >
                {row.name}
              </button>
            ) : (
              row.name
            ),
        },
        {
          id: "status",
          title: "状态",
          render: (row) => <StatusBadge status={row.status} />,
        },
        {
          id: "access",
          title: "控制台",
          render: (row) =>
            row.disallow_console
              ? "禁止访问"
              : row.code === "SUPER_ADMIN"
                ? "全部权限"
                : "按权限访问",
        },
      ]}
      rowActions={(row) => ({
        label: row.name,
        onView: canRead ? () => update({ role: row.id, tab: "" }) : undefined,
        onEdit:
          row.outside_scope ||
          row.code === "SUPER_ADMIN" ||
          !can("system:role:update")
            ? undefined
            : () => setAction({ kind: "edit", role: row }),
        assignment:
          row.outside_scope || row.code === "SUPER_ADMIN" || !canGrant
            ? undefined
            : {
                label: "权限设置",
                onSelect: () => update({ role: row.id, tab: "permissions" }),
              },
        onDelete:
          row.outside_scope ||
          row.code === "SUPER_ADMIN" ||
          !can("system:role:delete")
            ? undefined
            : () => setAction({ kind: "delete", role: row }),
      })}
      editor={
        deleting ? (
          <DeleteRecordDialog
            title="删除角色"
            name={deleting.name}
            description="此操作会解除已分配给用户的角色绑定，并清除该角色的权限绑定。"
            busy={saving}
            confirmDisabled={saveError?.stale}
            feedback={feedback}
            onCancel={closeForm}
            onConfirm={() => void save()}
          />
        ) : action ? (
          <RecordDialog
            title={editing ? "编辑角色" : "新增角色"}
            busy={saving}
            onClose={closeForm}
          >
            <RecordForm
              busy={saving}
              onCancel={closeForm}
              onSubmit={submitForm}
              submitDisabled={saveError?.stale}
            >
              <label className="grid gap-1.5 text-sm">
                角色编码
                <Input
                  name="code"
                  defaultValue={editing?.code}
                  readOnly={!!editing}
                  placeholder="例如 AUDITOR"
                  maxLength={64}
                  required
                />
              </label>
              <label className="grid gap-1.5 text-sm">
                角色名称
                <Input
                  name="name"
                  defaultValue={editing?.name}
                  maxLength={100}
                  required
                />
              </label>
              <label className="grid gap-1.5 text-sm">
                状态
                <select
                  name="status"
                  defaultValue={editing?.status ?? "ENABLED"}
                  className="h-8 rounded-lg border border-input bg-background px-2.5 text-sm"
                >
                  <option value="ENABLED">启用</option>
                  <option value="DISABLED">停用</option>
                </select>
              </label>
              {!editing && (
                <label className="flex items-center gap-2 text-sm">
                  <input
                    className="size-4 accent-primary"
                    type="checkbox"
                    name="disallow_console"
                  />
                  禁止访问控制台
                </label>
              )}
              {feedback}
            </RecordForm>
          </RecordDialog>
        ) : null
      }
    />
  )
}
