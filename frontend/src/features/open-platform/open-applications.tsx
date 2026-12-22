import { useState, type FormEvent, type ReactNode } from "react"
import { Blocks, KeyRound, Trash2 } from "lucide-react"

import { AdminList, ListSearch, StatusBadge } from "@/components/shared/admin-list"
import { DeleteRecordDialog, RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { useDefaultPageSize } from "@/hooks/use-default-page-size"
import { ApiError, mutationFailure } from "@/lib/http"
import { openApi, type OpenApplication, type OpenClient, type OpenClientKind } from "./api"
import { useAdminPage } from "@/hooks/use-admin-page"
import { OpenGrants } from "./open-grants"

const clientNames: Record<OpenClientKind, string> = { DESKTOP: "桌面 App", WEB: "Web 服务端", SPA: "纯静态 Web" }
const scopeNames = { openid: "统一登录", profile: "本人基础资料" }
const emptyFilters = { keyword: "", status: "" }

type Action =
  | { kind: "application"; app?: OpenApplication }
  | { kind: "delete"; app: OpenApplication }
  | { kind: "clients"; app: string }
  | { kind: "delete-client"; app: string; client: OpenClient }
  | { kind: "client"; app: string; client?: OpenClient }
  | { kind: "rotate"; app: string; client: OpenClient }
  | { kind: "grants"; app: string; client: OpenClient }
  | { kind: "secret"; app: string; client: OpenClient; secret: string }

export function OpenApplications({ token, onExpired }: { token: string; onExpired: (token: string) => void }) {
  const defaultPageSize = useDefaultPageSize()
  const [filters, setFilters] = useState(emptyFilters)
  const [page, setPage] = useState(1)
  const [size, setSize] = useState(defaultPageSize)
  const [revision, setRevision] = useState(0)
  const [action, setAction] = useState<Action>()
  const [busy, setBusy] = useState(false)
  const [stale, setStale] = useState(false)
  const [formError, setFormError] = useState("")
  const [notice, setNotice] = useState("")
  const current = useAdminPage({
    load: openApi.openApplications, token, onExpired, filters, page, pageSize: size, setPage, revision,
    fallback: "无法连接开放平台。",
  })

  function show(next?: Action) {
    if (stale) refresh()
    setStale(false)
    setFormError("")
    setAction(next)
  }

  function refresh() {
    setRevision((previous) => previous + 1)
  }

  function handleFailure(error: unknown) {
    if (error instanceof ApiError && error.status === 401) {
      onExpired(token)
      return
    }
    const creating = (action?.kind === "application" && !action.app) ||
      (action?.kind === "client" && !action.client)
    const failure = mutationFailure(error, !creating)
    setStale(failure.stale)
    setFormError(failure.message + (failure.stale ? " 关闭弹窗后将自动刷新列表。" : ""))
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!action || busy || stale) return
    const form = new FormData(event.currentTarget)
    setBusy(true)
    setNotice("")
    setFormError("")
    try {
      if (action.kind === "application") {
        await openApi.saveOpenApplication(token, {
          name: String(form.get("name")).trim(),
          enabled: form.has("enabled"),
          version: action.app?.version,
        }, action.app?.id)
        show()
      } else if (action.kind === "client" || action.kind === "rotate") {
        const client = action.kind === "rotate"
          ? await openApi.rotateOpenSecret(token, action.app, action.client)
          : await openApi.saveOpenClient(token, action.app, {
            name: String(form.get("name")).trim(),
            kind: (action.client?.kind ?? String(form.get("kind"))) as OpenClientKind,
            enabled: form.has("enabled"),
            redirect_uris: lines(form, "redirects"),
            origins: lines(form, "origins"),
            scopes: form.getAll("scopes").map(String),
            version: action.client?.version,
          }, action.client?.id)
        show(client.client_secret
          ? { kind: "secret", app: action.app, client, secret: client.client_secret }
          : { kind: "clients", app: action.app })
      }
      setNotice(action.kind === "rotate" ? "客户端密钥已轮换。" : "已保存配置。")
      refresh()
    } catch (error) {
      handleFailure(error)
    } finally {
      setBusy(false)
    }
  }

  async function confirmDelete(action: Extract<Action, { kind: "delete" | "delete-client" }>) {
    if (busy || stale) return
    setBusy(true)
    setNotice("")
    setFormError("")
    try {
      if (action.kind === "delete-client") {
        await openApi.deleteOpenClient(token, action.app, action.client)
        show({ kind: "clients", app: action.app })
        setNotice("客户端及其授权已删除。")
      } else {
        await openApi.deleteOpenApplication(token, action.app)
        show()
        setNotice("应用及其客户端和授权已删除。")
      }
      refresh()
    } catch (error) {
      handleFailure(error)
    } finally {
      setBusy(false)
    }
  }

  let editor: ReactNode
  if (action?.kind === "application") {
    editor = (
      <RecordDialog title={action.app ? "编辑应用" : "新增应用"} busy={busy} onClose={() => show()}>
        <RecordForm busy={busy} submitDisabled={stale} onCancel={() => show()} onSubmit={submit}>
          <Field label="应用名称"><Input name="name" maxLength={100} required defaultValue={action.app?.name} /></Field>
          <Toggle name="enabled" checked={action.app?.enabled ?? true}>启用应用</Toggle>
          {action.app?.enabled && <p className="text-xs text-muted-foreground">停用应用会撤销其所有客户端的授权会话。</p>}
          <FormError message={formError} />
        </RecordForm>
      </RecordDialog>
    )
  } else if (action?.kind === "delete") {
    const app = action.app
    editor = (
      <DeleteRecordDialog
        title="删除应用"
        name={app.name}
        description={`将一并删除 ${app.clients.length} 个客户端及其授权记录和令牌。已有登录会话将失效，删除后无法恢复。`}
        busy={busy}
        confirmDisabled={stale}
        feedback={<FormError message={formError} />}
        onCancel={() => show()}
        onConfirm={() => void confirmDelete(action)}
      />
    )
  } else if (action?.kind === "delete-client") {
    editor = (
      <DeleteRecordDialog
        title="删除客户端"
        name={action.client.name}
        description="该客户端的授权记录和令牌将一并删除，已有授权会话立即失效。所属应用和其他客户端不受影响。删除后无法恢复。"
        busy={busy}
        confirmDisabled={stale}
        feedback={<FormError message={formError} />}
        onCancel={() => show({ kind: "clients", app: action.app })}
        onConfirm={() => void confirmDelete(action)}
      />
    )
  } else if (action?.kind === "clients") {
    const app = current?.result?.data.find((row) => row.id === action.app)
    editor = (
      <RecordDialog title={app ? `${app.name} · 客户端` : "客户端"} onClose={() => show()}>
        {current?.error && (
          <>
            <FormError message={current.error} />
            <Button variant="outline" onClick={refresh}>重试</Button>
          </>
        )}
        {current?.result && !app && <p role="status">该应用已不在当前列表中，请返回列表重新查询。</p>}
        {!current && <p role="status">正在读取客户端…</p>}
        {app && (
          <div className="grid gap-3">
            {app.clients.length === 0 && <p className="text-sm text-muted-foreground">暂无客户端。</p>}
            {app.clients.map((client) => (
              <div key={client.id} className="grid gap-2 rounded-md border p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="min-w-0 font-medium wrap-anywhere">{client.name} · {clientNames[client.kind]}</span>
                  <StatusBadge status={client.enabled ? "ENABLED" : "DISABLED"} />
                </div>
                <code className="break-all text-xs text-muted-foreground">{client.client_id}</code>
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" variant="outline" onClick={() => show({ kind: "client", app: app.id, client })}>配置</Button>
                  <Button size="sm" variant="outline" onClick={() => show({ kind: "grants", app: app.id, client })}>授权会话</Button>
                  {client.kind === "WEB" && (
                    <Button size="sm" variant="outline" onClick={() => show({ kind: "rotate", app: app.id, client })}>轮换密钥</Button>
                  )}
                  <Button size="sm" variant="destructive" className="ml-auto"
                    aria-label={`删除客户端 ${client.name}`}
                    onClick={() => show({ kind: "delete-client", app: app.id, client })}>
                    <Trash2 />删除
                  </Button>
                </div>
              </div>
            ))}
            <Button className="justify-self-start" onClick={() => show({ kind: "client", app: app.id })}>新增客户端</Button>
          </div>
        )}
      </RecordDialog>
    )
  } else if (action?.kind === "client") {
    const back = () => show({ kind: "clients", app: action.app })
    editor = <ClientEditor key={action.client?.id ?? "new"} client={action.client} busy={busy} stale={stale} error={formError} onClose={back} onSubmit={submit} />
  } else if (action?.kind === "rotate") {
    const back = () => show({ kind: "clients", app: action.app })
    editor = (
      <RecordDialog title="轮换客户端密钥" busy={busy} onClose={back}>
        <RecordForm busy={busy} submitDisabled={stale} onCancel={back} onSubmit={submit}>
          <p className="text-sm">「{action.client.name}」的旧密钥将在保存后立即失效。</p>
          <FormError message={formError} />
        </RecordForm>
      </RecordDialog>
    )
  } else if (action?.kind === "secret") {
    editor = <ClientSecret client={action.client} secret={action.secret} onClose={() => show({ kind: "clients", app: action.app })} />
  } else if (action?.kind === "grants") {
    editor = <OpenGrants client={action.client} token={token} onExpired={onExpired} onClose={() => show({ kind: "clients", app: action.app })} />
  }

  return (
    <AdminList
      title="应用管理" entity="应用"
      loading={!current} error={current?.error} result={current?.result} notice={notice}
      empty="暂无开放平台应用。" editor={editor} rowKey={(row) => row.id}
      search={<ListSearch
        fields={[{ name: "keyword", label: "应用名称", placeholder: "搜索应用名称", maxLength: 100 }]}
        status values={filters} disabled={!!action}
        onSearch={(form) => { setFilters({ keyword: String(form.get("keyword") ?? ""), status: String(form.get("status") ?? "") }); setPage(1) }}
        onReset={() => { setFilters(emptyFilters); setPage(1) }}
      />}
      columns={[
        { id: "name", title: "应用名称", render: (row) => row.name },
        { id: "status", title: "状态", render: (row) => <StatusBadge status={row.enabled ? "ENABLED" : "DISABLED"} /> },
        { id: "clients", title: "客户端数", render: (row) => row.clients.length },
      ]}
      rowActions={(row) => ({
        label: row.name,
        onEdit: () => show({ kind: "application", app: row }),
        onDelete: () => show({ kind: "delete", app: row }),
        actions: [{ label: "客户端配置", icon: <Blocks />, onSelect: () => show({ kind: "clients", app: row.id }) }],
      })}
      batch={{
        token,
        onExpired,
        setNotice,
        resource: "open-applications",
        record: (row) => row,
        status: true,
        delete: true,
      }}
      onRefresh={refresh} onCreate={() => show({ kind: "application" })}
      onPageChange={setPage} onPageSizeChange={(next) => { setSize(next); setPage(1) }}
    />
  )
}

function ClientEditor({ client, busy, stale, error, onClose, onSubmit }: {
  client?: OpenClient
  busy: boolean
  stale: boolean
  error: string
  onClose: () => void
  onSubmit: (event: FormEvent<HTMLFormElement>) => void
}) {
  const [kind, setKind] = useState<OpenClientKind>(client?.kind ?? "DESKTOP")
  const redirectHint = kind === "DESKTOP" ? "http://127.0.0.1/oauth/callback" : "https://app.example.com/auth/callback"
  return (
    <RecordDialog title={client ? "编辑客户端" : "新增客户端"} busy={busy} onClose={onClose}>
      <RecordForm busy={busy} submitDisabled={stale} onCancel={onClose} onSubmit={onSubmit}>
        <Field label="客户端名称"><Input name="name" required maxLength={100} defaultValue={client?.name} /></Field>
        <Field label="客户端类型">
          <select name="kind" className="h-9 rounded-md border bg-background px-3" value={kind} disabled={!!client}
            onChange={(event) => setKind(event.target.value as OpenClientKind)}>
            {Object.entries(clientNames).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
          </select>
        </Field>
        <Field label="回调地址（每行一个）">
          <Textarea name="redirects" defaultValue={client?.redirect_uris.join("\n")} required placeholder={redirectHint} />
          {kind === "DESKTOP" && <span className="text-xs font-normal text-muted-foreground">登记回环地址和路径，登录时由桌面 App 选择端口。</span>}
        </Field>
        {kind === "SPA" && <Field label="浏览器来源（每行一个）"><Textarea name="origins" defaultValue={client?.origins.join("\n")} required placeholder="https://app.example.com" /></Field>}
        <div className="grid gap-2">
          <span className="text-sm font-medium">应用可申请的权限</span>
          <input type="hidden" name="scopes" value="openid" />
          <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked disabled />{scopeNames.openid}</label>
          <Toggle name="scopes" value="profile" checked={client?.scopes.includes("profile") ?? true}>{scopeNames.profile}</Toggle>
        </div>
        <Toggle name="enabled" checked={client?.enabled ?? true}>启用客户端</Toggle>
        {client?.enabled && <p className="text-xs text-muted-foreground">停用或修改可申请的权限会撤销该客户端的授权会话。</p>}
        <FormError message={error} />
      </RecordForm>
    </RecordDialog>
  )
}

function ClientSecret({ client, secret, onClose }: { client: OpenClient; secret: string; onClose: () => void }) {
  const [copied, setCopied] = useState("")
  async function copy() {
    try {
      await navigator.clipboard.writeText(secret)
      setCopied("已复制密钥。")
    } catch {
      setCopied("无法访问剪贴板，请手动复制。")
    }
  }
  return (
    <RecordDialog title="Web 客户端密钥" description="密钥仅展示一次，请保存到 Web 服务端的密钥配置。" onClose={onClose}>
      <Field label="客户端 ID"><Input value={client.client_id} readOnly /></Field>
      <Field label="客户端密钥"><Input value={secret} readOnly autoComplete="off" /></Field>
      <div className="flex items-center justify-between gap-2">
        <Button variant="outline" onClick={() => void copy()}><KeyRound /> 复制密钥</Button>
        <Button onClick={onClose}>完成</Button>
      </div>
      {copied && <p role="status" className="text-sm text-muted-foreground">{copied}</p>}
    </RecordDialog>
  )
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return <label className="grid gap-2 text-sm font-medium">{label}{children}</label>
}

function Toggle({ name, value, checked, children }: { name: string; value?: string; checked: boolean; children: ReactNode }) {
  return (
    <label className="flex items-center gap-2 text-sm">
      <input type="checkbox" name={name} value={value} defaultChecked={checked} />
      {children}
    </label>
  )
}

function FormError({ message }: { message: string }) {
  return message ? <p role="alert" className="text-sm text-destructive">{message}</p> : null
}

function lines(form: FormData, field: string) {
  return String(form.get(field) ?? "").split(/\r?\n/).map((line) => line.trim()).filter(Boolean)
}
