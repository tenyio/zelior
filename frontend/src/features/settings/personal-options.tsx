import { useEffect, useState } from "react"
import { Ellipsis, LogOut, Monitor, Smartphone, RefreshCw } from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "@/components/ui/dropdown-menu"
import { RecordDialog } from "@/components/shared/record-dialog"
import { useUnsavedChanges } from "@/components/shared/unsaved-changes"
import { request, ApiError } from "@/lib/http"
import { messageTime, type InboxProps } from "./use-inbox"

type Preferences = {
  version: number
  email_available: boolean
  login_inbox: boolean
  login_email: boolean
  password_inbox: boolean
  password_email: boolean
}
type Device = {
  id: string
  platform: string
  browser: string
  ip_address: string
  created_at: string
  last_seen: string
  current: boolean
}

function usePersonalData<T>({ token, onExpired }: InboxProps, path: string) {
  const [data, setData] = useState<T>()
  const [error, setError] = useState("")
  const [revision, setRevision] = useState(0)
  const reload = () => setRevision((n) => n + 1)
  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    void request<{ data: T }>(path, { token, signal })
      .then((response) => {
        if (signal.aborted) return
        setData(response.data)
        setError("")
      })
      .catch((reason: unknown) => {
        if (signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else setError("加载失败，请重试。")
      })
    return () => controller.abort()
  }, [path, token, onExpired, revision])
  return { data, error, setError, reload, setData }
}

function Feedback({ error, reload }: { error: string; reload: () => void }) {
  return error ? (
    <div
      role="alert"
      className="flex items-center justify-between gap-2 p-4 text-sm text-destructive"
    >
      {error}
      <Button variant="outline" onClick={reload}>
        刷新
      </Button>
    </div>
  ) : (
    <p role="status" className="p-4 text-sm text-muted-foreground">
      正在加载…
    </p>
  )
}

const events = [
  ["新设备登录", "login_inbox", "login_email"],
  ["修改登录密码", "password_inbox", "password_email"],
] as const

export function NotificationPreferences({
  verified,
  ...props
}: InboxProps & { verified: boolean }) {
  const path = "/me/notifications"
  const { data, error, setError, setData, reload } =
    usePersonalData<Preferences>(props, path)
  const [draft, setDraft] = useState<Preferences>()
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState("")
  const current = draft ?? data
  const dirty =
    !!data &&
    !!draft &&
    events.some(([, a, b]) => draft[a] !== data[a] || draft[b] !== data[b])
  const { prompt } = useUnsavedChanges(dirty, busy, true)
  if (!current) return <Feedback error={error} reload={reload} />
  async function save() {
    if (!draft || !dirty || busy) return
    setBusy(true)
    setError("")
    const {
      version,
      login_email,
      login_inbox,
      password_inbox,
      password_email,
    } = draft
    try {
      await request<void>(path, {
        method: "PUT",
        token: props.token,
        body: {
          version,
          login_email,
          login_inbox,
          password_inbox,
          password_email,
        },
      })
      setData({ ...draft, version: version + 1 })
      setDraft(undefined)
      setNotice("通知配置已保存。")
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401)
        props.onExpired(props.token)
      else
        setError(
          reason instanceof ApiError ? reason.message : "保存失败，请稍后重试。"
        )
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <table className="w-full table-fixed text-center text-sm">
        <thead className="bg-muted/40 text-xs text-muted-foreground">
          <tr>
            <th className="w-[44%] px-3 py-3 text-left font-medium sm:px-5">
              通知类型
            </th>
            <th className="font-medium">站内消息</th>
            <th className="font-medium">邮件通知</th>
          </tr>
        </thead>
        <tbody>
          {events.map(([label, inbox, email]) => (
            <tr key={label} className="border-t">
              <th
                scope="row"
                className="px-3 py-4 text-left font-medium sm:px-5"
              >
                {label}
              </th>
              {([inbox, email] as const).map((key) => (
                <td key={key}>
                  <button
                    type="button"
                    role="switch"
                    aria-label={
                      label + " · " + (key === email ? "邮件通知" : "站内消息")
                    }
                    aria-checked={current[key]}
                    disabled={
                      busy ||
                      (key === email &&
                        !current.email_available &&
                        !current[key])
                    }
                    className="inline-flex h-5 w-9 items-center rounded-full bg-muted-foreground/40 px-0.5 align-middle transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40 aria-checked:bg-primary"
                    onClick={() => {
                      setDraft({ ...current, [key]: !current[key] })
                      setNotice("")
                    }}
                  >
                    <span
                      className={
                        "size-4 rounded-full bg-white shadow-sm transition-transform dark:bg-background " +
                        (current[key] ? "translate-x-4" : "")
                      }
                    />
                  </button>
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      {!current.email_available && (
        <p className="border-t px-4 py-3 text-xs text-muted-foreground">
          {verified
            ? "系统暂未启用邮件服务。"
            : "在个人资料中绑定并验证邮箱后可开启邮件通知。"}
        </p>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2 border-t p-3 sm:px-5">
        <span className="text-xs text-muted-foreground" role="status">
          {notice || "验证码仍会按需发送。"}
        </span>
        <div className="ml-auto flex gap-2">
          {dirty && (
            <Button
              variant="outline"
              disabled={busy}
              onClick={() => {
                setDraft(undefined)
                setError("")
                reload()
              }}
            >
              取消
            </Button>
          )}
          <Button disabled={!dirty || busy} onClick={() => void save()}>
            {busy ? "正在保存…" : "保存"}
          </Button>
        </div>
      </div>
      {error && (
        <Feedback
          error={error}
          reload={() => {
            setDraft(undefined)
            reload()
          }}
        />
      )}
      {prompt}
    </>
  )
}

export function LoginDevices(props: InboxProps) {
  const path = "/me/devices"
  const { data, error, setError, reload } = usePersonalData<Device[]>(
    props,
    path
  )
  const [target, setTarget] = useState<Device>()
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState("")
  async function revoke() {
    if (!target || busy) return
    setBusy(true)
    try {
      await request<void>(path + "/" + target.id, {
        token: props.token,
        method: "DELETE",
        body: {},
      })
      setTarget(undefined)
      setError("")
      reload()
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401)
        props.onExpired(props.token)
      else
        setFailure(
          reason instanceof ApiError ? reason.message : "撤销失败，请重试。"
        )
    } finally {
      setBusy(false)
    }
  }
  if (!data || error) return <Feedback error={error} reload={reload} />
  return (
    <>
      <div className="flex items-center justify-between gap-3 border-b px-3 py-2 text-sm text-muted-foreground sm:px-5">
        <span>当前有 {data.length} 台设备登录</span>
        <Button variant="ghost" size="sm" onClick={reload}>
          <RefreshCw />
          刷新
        </Button>
      </div>
      <ul className="divide-y">
        {data.map((d) => {
          const Icon = /iPhone|Android|iPad/.test(d.platform)
            ? Smartphone
            : Monitor
          return (
            <li
              key={d.id}
              className="flex min-w-0 items-center gap-3 px-3 py-4 text-sm sm:px-5"
            >
              <span
                className={
                  "size-1.5 shrink-0 rounded-full " +
                  (d.current ? "bg-emerald-500" : "bg-muted-foreground/40")
                }
              />
              <Icon aria-hidden="true" className="size-5 shrink-0" />
              <div className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-x-4 gap-y-1">
                <div>
                  <p className="flex flex-wrap items-center gap-2 font-medium">
                    {d.platform || "其他设备"}
                    {d.current && (
                      <span className="rounded-md border px-1.5 py-0.5 text-xs font-normal">
                        当前设备
                      </span>
                    )}
                  </p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {d.browser || "其他客户端"}
                  </p>
                </div>
                <div className="flex flex-wrap gap-x-5 gap-y-1 text-xs wrap-anywhere text-muted-foreground">
                  <span>{d.ip_address}</span>
                  <time
                    title={new Date(d.last_seen).toLocaleString()}
                    dateTime={d.last_seen}
                  >
                    上次访问 {messageTime(d.last_seen)}
                  </time>
                </div>
              </div>
              {d.current ? (
                <span className="hidden size-8 sm:block" />
              ) : (
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={d.platform + " 设备操作"}
                    >
                      <Ellipsis />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem
                      variant="destructive"
                      onSelect={() => {
                        setFailure("")
                        setTarget(d)
                      }}
                    >
                      <LogOut />
                      撤销登录
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              )}
            </li>
          )
        })}
      </ul>
      {target && (
        <RecordDialog
          title="撤销登录"
          description={
            "确认让 " +
            target.platform +
            " 上的 " +
            (target.browser || "客户端") +
            " 退出登录？该设备下次访问时需要重新登录。"
          }
          busy={busy}
          onClose={() => setTarget(undefined)}
        >
          {failure && (
            <p role="alert" className="text-sm text-destructive">
              {failure}
            </p>
          )}
          <div className="flex justify-end gap-2">
            <Button
              variant="outline"
              disabled={busy}
              onClick={() => setTarget(undefined)}
            >
              取消
            </Button>
            <Button
              variant="destructive"
              disabled={busy}
              onClick={() => void revoke()}
            >
              确认撤销
            </Button>
          </div>
        </RecordDialog>
      )}
    </>
  )
}
