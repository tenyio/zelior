import { requestPageLeave } from "@/lib/page-location"
import { NameAvatar } from "@/components/shared/name-avatar"
import { useEffect, useState, type FormEvent } from "react"
import { UserPlus } from "lucide-react"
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
import { UserRolesDialog } from "./user-roles-dialog"
import { api, ApiError, mutationFailure, type User, type UserActivation } from "@/lib/api"
import type { ListPage } from "@/lib/list-query"

const emptyFilters = { username: "", status: "" }
type UserForm =
  | { kind: "create" }
  | { kind: "edit" | "delete" | "roles" | "password"; user: User }

export function Users({
  token,
  onExpired,
  can,
  isSuperAdmin,
  onAccessChange,
  permissionRevision,
}: {
  permissionRevision?: string
  token: string
  onExpired: (token: string) => void
  can: (permission: string) => boolean
  isSuperAdmin: boolean
  onAccessChange: () => void
}) {
  const [filters, setFilters] = useState(emptyFilters)
  const [page, setPage] = useState(1)
  const defaultPageSize = useDefaultPageSize()
  const [pageSize, setPageSize] = useState(defaultPageSize)
  const [refresh, setRefresh] = useState(0)
  const [result, setResult] = useState<ListPage<User>>()
  const [error, setError] = useState("")
  const [loading, setLoading] = useState(true)
  const [selected, setSelected] = useState<string>()
  const [form, setForm] = useState<UserForm>()
  const [issuedActivation, setIssuedActivation] = useState<(UserActivation & { username: string })>()
  const editing = form?.kind === "edit" ? form.user : undefined
  const deleting = form?.kind === "delete" ? form.user : undefined
  const resetting = form?.kind === "password" ? form.user : undefined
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
    let correctingPage = false
    api
      .users(token, params, controller.signal)
      .then((data) => {
        if (controller.signal.aborted) return
        const lastPage = Math.max(1, Math.ceil(data.total / data.page_size))
        if (page > lastPage) {
          correctingPage = true
          setPage(lastPage)
        } else {
          setResult(data)
        }
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else
          setError(
            reason instanceof ApiError ? reason.message : "无法加载用户列表。"
          )
      })
      .finally(() => {
        if (!controller.signal.aborted && !correctingPage) setLoading(false)
      })
    return () => controller.abort()
  }, [token, filters, page, pageSize, refresh, onExpired, permissionRevision])

  function reload(nextPage: number) {
    setPage(nextPage)
    setError("")
    setLoading(true)
    setResult(undefined)
    setSelected(undefined)
    setRefresh((value) => value + 1)
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (saving || saveError?.stale) return
    const fields = new FormData(event.currentTarget)
    const password = String(fields.get("password") ?? "")
    if (resetting?.is_super_admin && password !== fields.get("confirm_password")) {
      setSaveError({ message: "两次输入的新密码不一致。" })
      return
    }
    setSaving(true)
    setSaveError(undefined)
    setNotice("")
    try {
      if (resetting) {
        const activation = await api.resetUserPassword(
          token,
          resetting.id,
          resetting.version,
          resetting.is_super_admin ? password : undefined
        )
        closeForm()
        if (activation) setIssuedActivation({ ...activation, username: resetting.username })
        setNotice(`已重置用户「${resetting.username}」的密码。`)
        reload(page)
        return
      }
      const details = {
        display_name: String(fields.get("display_name") ?? "").trim(),
        status:
          fields.get("status") === "DISABLED"
            ? ("DISABLED" as const)
            : ("ENABLED" as const),
      }
      let username: string
      if (editing) {
        const row = await api.updateUser(token, editing.id, {
            ...details,
            version: editing.version,
          })
        username = row.username
      } else {
        const row = await api.createUser(token, {
            ...details,
            username: String(fields.get("username") ?? "").trim(),
            invite_email: String(fields.get("invite_email") ?? "").trim(),
          })
        username = row.username
        setIssuedActivation({ ...row.activation, username })
      }
      setForm(undefined)
      setNotice(`已${editing ? "保存" : "新增"}用户「${username}」。`)
      if (editing && details.status !== editing.status) onAccessChange()
      reload(page)
    } catch (reason) {
      handleSaveError(reason)
    } finally {
      setSaving(false)
    }
  }

  async function remove() {
    if (!deleting || saving || saveError?.stale) return
    setSaving(true)
    setSaveError(undefined)
    setNotice("")
    try {
      await api.deleteUser(token, deleting.id, deleting.version)
      setForm(undefined)
      setNotice(`已删除用户「${deleting.username}」。`)
      onAccessChange()
      reload(page)
    } catch (reason) {
      handleSaveError(reason)
    } finally {
      setSaving(false)
    }
  }

  function handleSaveError(reason: unknown) {
    if (reason instanceof ApiError && reason.status === 401) onExpired(token)
    else setSaveError(mutationFailure(reason))
  }

  function closeForm() {
    setForm(undefined)
    setSaveError(undefined)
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
          onClick={() => requestPageLeave(() => {
            closeForm()
            reload(page)
          })}
        >
          刷新列表
        </Button>
      )}
    </div>
  )

  return (
    <AdminList
      title="用户管理"
      entityList
      selectionCopy={{ label: "复制账号", value: (row) => row.username }}
      createIcon={<UserPlus aria-hidden="true" />}
      entity="用户"
      result={result}
      loading={loading}
      error={error}
      notice={notice}
      empty="没有符合条件的用户。"
      rowKey={(row) => row.id}
      batch={{
        token,
        onExpired,
        setNotice,
        resource: "users",
        record: (row) => row,
        status: can("system:user:update"),
        delete: can("system:user:delete"),
        selectable: (row) => !row.is_super_admin && !row.outside_scope,
        onAccessChange,
      }}
      onRefresh={() => reload(page)}
      onPageChange={reload}
      onPageSizeChange={(size) => {
        setPageSize(size)
        reload(1)
      }}
      onCreate={
        can("system:user:create")
          ? () => setForm({ kind: "create" })
          : undefined
      }
      search={
        <ListSearch
          values={filters}
          disabled={!!selected || !!form || !!issuedActivation}
          fields={[
            {
              name: "username",
              label: "账号",
              placeholder: "搜索账号",
              maxLength: 64,
            },
          ]}
          status
          onSearch={(fields) => {
            setFilters({
              username: String(fields.get("username") ?? "").trim(),
              status: String(fields.get("status") ?? ""),
            })
            reload(1)
          }}
          onReset={() => {
            setFilters(emptyFilters)
            reload(1)
          }}
        />
      }
      columns={[
        {
          id: "username",
          title: "账号",
          render: (row) => (
            <div className="flex min-w-0 items-center gap-3 py-1.5">
              <NameAvatar name={row.display_name || row.username} />
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="truncate font-medium">{row.display_name || row.username}</span>
                  {row.is_super_admin && <span className="shrink-0 rounded bg-primary/10 px-1.5 py-0.5 text-xs text-primary">超管</span>}
                </div>
                <p className="truncate text-xs text-muted-foreground">@{row.username}</p>
              </div>
            </div>
          ),
        },
        {
          id: "created",
          title: "创建时间",
          className: "text-muted-foreground",
          render: (row) => (
            <time dateTime={row.created_at}>
              <span className="@2xl/content:hidden">创建于 </span>
              {new Date(row.created_at).toLocaleDateString()}
            </time>
          ),
        },
        {
          id: "status",
          title: "状态",
          render: (row) => (
            <span className="flex flex-wrap items-center gap-2">
              <StatusBadge status={row.status} />
              {row.activation_required && <span className="text-xs text-muted-foreground">待激活</span>}
            </span>
          ),
        },
      ]}
      rowActions={(row) => ({
        label: row.username,
        onView: can("system:user:read") ? () => setSelected(row.id) : undefined,
        onEdit:
          can("system:user:update") && !row.outside_scope && (!row.is_super_admin || isSuperAdmin)
            ? () => setForm({ kind: "edit", user: row })
            : undefined,
        assignment:
          !row.outside_scope && !row.is_super_admin && can("system:user:grant")
            ? {
                label: "分配角色",
                onSelect: () => setForm({ kind: "roles", user: row }),
              }
            : undefined,
        onResetPassword:
          can("system:user:reset-password") &&
          !row.outside_scope && (!row.is_super_admin || isSuperAdmin)
            ? () => setForm({ kind: "password", user: row })
            : undefined,
        onDelete:
          !row.outside_scope && !row.is_super_admin && can("system:user:delete")
            ? () => setForm({ kind: "delete", user: row })
            : undefined,
      })}
      editor={
        issuedActivation ? (
          <RecordDialog
            title="一次性账号激活码"
            description={issuedActivation.delivery === "sent"
              ? "已向收件邮箱发送激活码，请告知用户登录账号。"
              : `${issuedActivation.delivery === "failed" ? "邮件发送失败。" : ""}请将激活码私下交给「${issuedActivation.username}」。用户可在登录页选择「激活账号」。`}
            onClose={() => setIssuedActivation(undefined)}
          >
            <div className="grid gap-3">
              {issuedActivation.code && <Input aria-label="一次性激活码" className="font-mono" readOnly value={issuedActivation.code} onFocus={(event) => event.currentTarget.select()} />}
              <p className="text-sm text-muted-foreground">
                有效至 {new Date(issuedActivation.expires_at).toLocaleString()}。关闭后可重置密码获取新码。
              </p>
              <Button className="justify-self-end" onClick={() => setIssuedActivation(undefined)}>完成</Button>
            </div>
          </RecordDialog>
        ) : form?.kind === "roles" ? (
          <UserRolesDialog
            key={permissionRevision}
            token={token}
            user={form.user}
            onExpired={onExpired}
            onClose={closeForm}
            onSaved={() => {
              closeForm()
              setNotice(`已保存用户「${form.user.username}」的角色。`)
              reload(page)
              onAccessChange()
            }}
          />
        ) : resetting ? (
          <RecordDialog
            title="重置密码"
            description={resetting.is_super_admin
              ? `为超级管理员「${resetting.username}」设置专用密码。重置后原会话失效。`
              : `为用户「${resetting.username}」签发新激活码。重置后原会话失效，用户需重新设置个人密码。`}
            busy={saving}
            onClose={closeForm}
          >
            <RecordForm
              busy={saving}
              onCancel={closeForm}
              onSubmit={save}
              submitDisabled={saveError?.stale}
            >
              {resetting.is_super_admin && <><label className="grid gap-1.5 text-sm">
                新密码
                <Input
                  name="password"
                  type="password"
                  autoComplete="new-password"
                  required
                  minLength={10}
                  maxLength={128}
                />
              </label>
              <label className="grid gap-1.5 text-sm">
                确认新密码
                <Input
                  name="confirm_password"
                  type="password"
                  autoComplete="new-password"
                  required
                  minLength={10}
                  maxLength={128}
                />
              </label></>}
              {feedback}
            </RecordForm>
          </RecordDialog>
        ) : deleting ? (
          <DeleteRecordDialog
            title="删除用户"
            name={deleting.username}
            busy={saving}
            confirmDisabled={saveError?.stale}
            feedback={feedback}
            onCancel={closeForm}
            onConfirm={() => void remove()}
          />
        ) : form ? (
          <RecordDialog
            title={editing ? "编辑用户" : "新增用户"}
            description={editing ? undefined : "保存后生成一次性激活码，新用户使用账号和激活码设置个人密码。"}
            busy={saving}
            onClose={closeForm}
          >
            <RecordForm
              busy={saving}
              onCancel={closeForm}
              onSubmit={save}
              submitDisabled={saveError?.stale}
            >
              <label className="grid gap-1.5 text-sm">
                账号
                <Input
                  name="username"
                  defaultValue={editing?.username}
                  disabled={!!editing}
                  required={!editing}
                  maxLength={64}
                  autoComplete="off"
                />
              </label>
              {!editing && (
                <label className="grid gap-1.5 text-sm">
                  邀请邮箱（可选，仅发送激活码）
                  <Input type="email" name="invite_email" autoComplete="off" maxLength={254} />
                </label>
              )}
              <label className="grid gap-1.5 text-sm">
                显示名称
                <Input
                  name="display_name"
                  defaultValue={editing?.display_name}
                  required
                  maxLength={100}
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
              title="用户详情"
              token={token}
              id={selected}
              load={api.user}
              onExpired={onExpired}
              onClose={() => setSelected(undefined)}
              fields={(row) => [
                { label: "账号", value: row.username },
                { label: "显示名称", value: row.display_name },
                { label: "状态", value: <StatusBadge status={row.status} /> },
                {
                  label: "创建时间",
                  value: new Date(row.created_at).toLocaleString(),
                },
                {
                  label: "更新时间",
                  value: new Date(row.updated_at).toLocaleString(),
                },
              ]}
            />
          )
        )
      }
    />
  )
}
