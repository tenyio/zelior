import { useEffect, useState, type FormEvent } from "react"
import { useDefaultPageSize } from "@/hooks/use-default-page-size"

import { AdminList, ListSearch, StatusBadge } from "@/components/shared/admin-list"
import {
  DeleteRecordDialog,
  RecordDetails,
  RecordDialog,
  RecordForm,
} from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { RoleMenusDialog } from "./role-menus-dialog"
import { api, ApiError, type Role } from "@/lib/api"
import type { ListPage } from "@/lib/list-query"

const emptyFilters = { keyword: "", status: "" }
type RoleAction =
  { kind: "create" } | { kind: "edit" | "delete" | "menus"; role: Role }

export function Roles({
  token,
  onExpired,
  can,
  onAccessChange,
}: {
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
  const requestKey = JSON.stringify([filters, page, pageSize, revision])
  const [response, setResponse] = useState<{
    key: string
    result?: ListPage<Role>
    error?: string
  }>()
  const [selected, setSelected] = useState<string>()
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
    if (!action || action.kind === "menus" || saving || saveError?.stale) return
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
      else
        setSaveError(
          reason instanceof ApiError
            ? {
                message: reason.message,
                stale: reason.code === "VERSION_CONFLICT",
              }
            : { message: "无法确认操作结果，请刷新列表后重试。" }
        )
    } finally {
      setSaving(false)
    }
  }

  function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void save(new FormData(event.currentTarget))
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
          onClick={() => {
            closeForm()
            setRevision((value) => value + 1)
          }}
        >
          刷新列表
        </Button>
      )}
    </div>
  )

  return (
    <AdminList
      title="角色管理"
      description="管理角色及其菜单权限。"
      entity="角色"
      result={response?.key === requestKey ? response.result : undefined}
      error={response?.key === requestKey ? response.error : undefined}
      loading={response?.key !== requestKey}
      notice={notice}
      empty="没有符合条件的角色。"
      rowKey={(row) => row.id}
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
          disabled={!!action || !!selected}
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
        { id: "name", title: "角色名称", render: (row) => row.name },
        {
          id: "status",
          title: "状态",
          render: (row) => <StatusBadge status={row.status} />,
        },
      ]}
      rowActions={(row) => ({
        label: row.name,
        onView: can("system:role:read") ? () => setSelected(row.id) : undefined,
        onEdit:
          row.code === "SUPER_ADMIN" || !can("system:role:update")
            ? undefined
            : () => setAction({ kind: "edit", role: row }),
        assignment:
          row.code === "SUPER_ADMIN" || !can("system:role:grant")
            ? undefined
            : {
                label: "分配菜单权限",
                onSelect: () => setAction({ kind: "menus", role: row }),
              },
        onDelete:
          row.code === "SUPER_ADMIN" || !can("system:role:delete")
            ? undefined
            : () => setAction({ kind: "delete", role: row }),
      })}
      editor={
        action?.kind === "menus" ? (
          <RoleMenusDialog
            token={token}
            role={action.role}
            onExpired={onExpired}
            onClose={closeForm}
            onSaved={() => {
              setNotice(`已保存角色「${action.role.name}」的菜单权限。`)
              closeForm()
              setRevision((value) => value + 1)
              onAccessChange()
            }}
          />
        ) : deleting ? (
          <DeleteRecordDialog
            title="删除角色"
            name={deleting.name}
            description="此操作会解除已分配给用户的角色绑定，并清除该角色的菜单授权。"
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
              {feedback}
            </RecordForm>
          </RecordDialog>
        ) : (
          selected && (
            <RecordDetails
              key={selected}
              title="角色详情"
              token={token}
              id={selected}
              load={api.role}
              onExpired={onExpired}
              onClose={() => setSelected(undefined)}
              fields={(role) => [
                { label: "角色编码", value: role.code },
                { label: "角色名称", value: role.name },
                { label: "状态", value: <StatusBadge status={role.status} /> },
                {
                  label: "创建时间",
                  value: new Date(role.created_at).toLocaleString(),
                },
                {
                  label: "更新时间",
                  value: new Date(role.updated_at).toLocaleString(),
                },
              ]}
            />
          )
        )
      }
    />
  )
}
