import { useState, useEffect, type ReactNode } from "react"
import {
  Folder,
  Bell,
  ChevronRight,
  Mail,
  MessageSquare,
  ArrowLeft,
  Eye,
  EyeOff,
} from "lucide-react"
import { PageHeader, HeaderButton } from "@/components/shared/page-header"
import { PageLink } from "@/components/shared/page-link"
import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import { UnsavedChanges } from "@/components/shared/unsaved-changes"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Choose, Field, Note } from "@/features/content/controls"
import { request, ApiError, mutationFailure } from "@/lib/http"
import type { SettingsProps } from "./types"
import { systemSettingsHref } from "@/lib/console-menu"

type Props = Pick<SettingsProps, "token" | "onExpired">
type Choice = {
  id: string
  name: string
  available: boolean
}
type Defaults = {
  version: number
  admin_policy: string | null
  admin_group: string | null
  personal_policy: string | null
  personal_group: string | null
  avatar_policy: string | null
}
type UploadData = { groups: Choice[]; policies: Choice[]; defaults: Defaults }
type Channel = "email" | "sms"
type Notifier = {
  version: number
  enabled: boolean
  server_default: boolean
  host: string
  port: number
  mode: string
  from: string
  name: string
  username: string
  provider: string
  region: string
  app_id: string
  signature: string
  template: string
  international: boolean
  global_signature: string
  global_template: string
  ttl: number
  length: number
  has_secret: boolean
  secret_unavailable?: boolean
}
type Draft = Notifier & {
  access_id?: string
  secret?: string
  clear_secret?: boolean
}
type Notifications = {
  email: Notifier
  sms: Notifier
  local: boolean
  can_store_keys: boolean
  fallback: boolean
}
const base = systemSettingsHref
const notifications = "/settings/notifications"
const attachments = "/settings/attachments"
const labels = { sms: "短信通知", email: "邮件通知" }

function useResource<T>({ token, onExpired }: Props, path: string) {
  const [data, setData] = useState<T>()
  const [error, setError] = useState("")
  const [revision, refresh] = useState(0)
  useEffect(() => {
    const controller = new AbortController()
    request<{ data: T }>(path, { token, signal: controller.signal })
      .then(({ data }) => {
        if (!controller.signal.aborted) setData(data)
      })
      .catch((e: unknown) => {
        if (controller.signal.aborted) return
        if (e instanceof ApiError && e.status === 401) onExpired(token)
        else setError(e instanceof ApiError ? e.message : "加载失败，请重试。")
      })
    return () => controller.abort()
  }, [token, onExpired, path, revision])
  function reload() {
    setError("")
    setData(undefined)
    refresh((v) => v + 1)
  }
  return {
    data,
    reload,
    loading: !data && (
      <div className="flex items-center gap-2 p-4 text-sm text-muted-foreground">
        {error ? (
          <>
            <Note error={error} />
            <Button size="sm" variant="outline" onClick={reload}>
              重试
            </Button>
          </>
        ) : (
          "加载中…"
        )}
      </div>
    ),
  }
}

function Summary({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-h-12 flex-wrap items-center justify-between gap-2 px-4 py-3 text-sm sm:px-5">
      <span>{label}</span>
      <span className="flex min-w-0 flex-wrap items-center justify-end gap-1.5 text-muted-foreground">
        {children}
      </span>
    </div>
  )
}
function ChoiceName({
  items,
  id,
  fallback,
}: {
  items: Choice[]
  id: string | null
  fallback: string
}) {
  const item = items.find((i) => i.id === id)
  return item ? (
    <span className="max-w-full rounded-md border px-2 py-0.5 text-xs wrap-anywhere text-foreground">
      {item.name}
      {!item.available && "（不可用）"}
    </span>
  ) : (
    <span className="text-xs">{fallback}</span>
  )
}
function SelectChoice({
  items,
  label,
  value,
  empty,
  change,
  disabled,
}: {
  items: Choice[]
  label: string
  value: string | null
  empty: string
  change: (id: string | null) => void
  disabled?: boolean
}) {
  return (
    <Field label={label}>
      <Choose
        value={value ?? ""}
        disabled={disabled}
        onChange={(e) => change(e.target.value || null)}
      >
        <option value="">{empty}</option>
        {items.map((i) => (
          <option key={i.id} value={i.id} disabled={!i.available}>
            {i.name}
            {!i.available && "（不可用）"}
          </option>
        ))}
      </Choose>
    </Field>
  )
}
const scopes = [
  ["admin", "管理端", "附件库上传时预选此策略和分组。手动选择的筛选条件优先。"],
  ["personal", "个人中心", "登录用户可上传公开附件。请勿上传私密资料。"],
  [
    "avatar",
    "头像",
    "仅支持 PNG、JPEG 和 GIF，最大 5 MB，宽高不超过 4096 像素。",
  ],
] as const
export function UploadSettings({
  hidden,
  onState,
  ...props
}: Props & {
  hidden: boolean
  onState: (state: { dirty: boolean; saving: boolean }) => void
}) {
  const { data, reload, loading } = useResource<UploadData>(props, attachments)
  const [draft, setDraft] = useState<Defaults>()
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState("")
  const [saved, setSaved] = useState(false)
  const dirty =
    !!draft && JSON.stringify(draft) !== JSON.stringify(data?.defaults)
  useEffect(() => {
    onState({ dirty, saving })
  }, [onState, dirty, saving])
  function cancel() {
    setDraft(undefined)
    setError("")
  }
  async function save() {
    if (!dirty || saving) return
    setSaving(true)
    setError("")
    try {
      await request(attachments, {
        method: "PUT",
        token: props.token,
        body: draft,
      })
      cancel()
      setSaved(true)
      reload()
    } catch (e) {
      if (e instanceof ApiError && e.status === 401)
        props.onExpired(props.token)
      else setError(mutationFailure(e).message)
    } finally {
      setSaving(false)
    }
  }
  const current = draft ?? data?.defaults
  return (
    <section
      hidden={hidden}
      id="setting-attachments"
      data-setting="attachments"
      aria-label="附件设置"
      className="surface min-w-0 overflow-hidden"
    >
      <div className="flex min-h-[49px] flex-wrap items-center gap-2 border-b px-4 py-2.5 sm:px-5">
        <h2 className="mr-auto flex items-center gap-2 font-semibold">
          <Folder className="size-4 text-muted-foreground" />
          附件设置
        </h2>
        {saved && (
          <span role="status" className="text-xs text-muted-foreground">
            已保存
          </span>
        )}
        {draft ? (
          <>
            <Button
              variant="outline"
              size="sm"
              disabled={saving}
              onClick={cancel}
            >
              取消
            </Button>
            <Button
              aria-label="保存附件设置"
              size="sm"
              disabled={saving || !dirty}
              onClick={() => void save()}
            >
              {saving ? "保存中…" : "保存"}
            </Button>
          </>
        ) : (
          <Button
            variant="outline"
            size="sm"
            aria-label="编辑附件设置"
            disabled={!data}
            onClick={() => {
              setSaved(false)
              setDraft(data?.defaults)
            }}
          >
            编辑
          </Button>
        )}
      </div>
      {loading}
      {error && (
        <div className="flex items-center justify-between gap-2 border-b p-3">
          <Note error={error} />
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              cancel()
              reload()
            }}
          >
            放弃并刷新
          </Button>
        </div>
      )}
      {data && current && (
        <div className="divide-y">
          {scopes.map(([key, title, hint]) => {
            const policies = data.policies
            const policyKey = `${key}_policy` as const
            const groupKey = key === "admin" ? "admin_group" : "personal_group"
            const empty = key === "admin" ? "沿用上次选择" : "未开放"
            return draft ? (
              <fieldset
                key={key}
                className="grid min-w-0 gap-3 px-4 py-4 sm:px-5"
                disabled={saving}
              >
                <div>
                  <h3 className="text-sm font-medium">{title}附件配置</h3>
                  <p className="mt-1 text-xs leading-5 text-muted-foreground">
                    {hint}
                  </p>
                </div>
                <div className="grid min-w-0 gap-3 @xl/settings:grid-cols-2">
                  <SelectChoice
                    label="存储策略"
                    empty={empty}
                    items={policies}
                    value={draft[policyKey]}
                    change={(id) =>
                      setDraft({
                        ...draft,
                        [policyKey]: id,
                        ...(key === "personal" && !id
                          ? { personal_group: null }
                          : {}),
                      })
                    }
                  />
                  {key !== "avatar" && (
                    <SelectChoice
                      label="附件分组"
                      empty="未分组"
                      disabled={key === "personal" && !draft.personal_policy}
                      items={data.groups}
                      value={draft[groupKey]}
                      change={(id) => setDraft({ ...draft, [groupKey]: id })}
                    />
                  )}
                </div>
              </fieldset>
            ) : (
              <Summary label={title} key={key}>
                <ChoiceName
                  items={policies}
                  id={current[policyKey]}
                  fallback={empty}
                />
                {key !== "avatar" &&
                  (current[policyKey] || current[groupKey]) && (
                    <ChoiceName
                      items={data.groups}
                      id={current[groupKey]}
                      fallback="未分组"
                    />
                  )}
              </Summary>
            )
          })}
        </div>
      )}
    </section>
  )
}

export function NotificationRows({
  hidden,
  ...props
}: Props & { hidden: boolean }) {
  const { data, loading } = useResource<Notifications>(props, notifications)
  return (
    <section
      hidden={hidden}
      id="setting-notifications"
      data-setting="notifications"
      aria-label="通知设置"
      className="surface min-w-0 overflow-hidden"
    >
      <h2 className="flex min-h-[49px] items-center gap-2 border-b px-4 py-2.5 font-semibold sm:px-5">
        <Bell className="size-4 text-muted-foreground" />
        通知设置
      </h2>
      {loading}
      {data && (
        <div className="divide-y">
          {(["sms", "email"] as const).map((channel) => (
            <PageLink
              key={channel}
              className="flex items-center justify-between gap-3 px-4 py-3 text-sm hover:bg-muted/60 sm:px-5"
              href={base + "?channel=" + channel}
            >
              <span>
                {labels[channel]}
                <span className="mt-0.5 block text-xs text-muted-foreground">
                  通过{channel === "email" ? "邮件" : "短信"}将通知发送给用户
                </span>
              </span>
              <span className="flex shrink-0 items-center gap-2 text-muted-foreground">
                {data[channel].secret_unavailable
                  ? "凭据需更新"
                  : data[channel].enabled
                    ? "已开启"
                    : "已关闭"}
                <ChevronRight className="size-4" />
              </span>
            </PageLink>
          ))}
        </div>
      )}
    </section>
  )
}

function Toggle({
  label,
  hint,
  checked,
  onChange,
}: {
  label: string
  hint?: string
  checked: boolean
  onChange: (next: boolean) => void
}) {
  return (
    <label className="flex min-w-0 cursor-pointer items-start gap-2 text-sm font-medium">
      <input
        className="mt-0.5 size-4 shrink-0 accent-primary"
        type="checkbox"
        checked={checked}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span>
        {label}
        {hint && (
          <span className="mt-1 block text-xs leading-5 font-normal text-muted-foreground">
            {hint}
          </span>
        )}
      </span>
    </label>
  )
}
function SecretField({
  label,
  value,
  set,
  stored,
}: {
  label: string
  value: string
  set: (s: string) => void
  stored: boolean
}) {
  const [shown, show] = useState(false)
  return (
    <div className="relative min-w-0">
      <Field label={label}>
        <Input
          autoComplete="new-password"
          className="pr-10"
          type={shown ? "text" : "password"}
          value={value}
          placeholder={stored ? "已配置，留空保留" : ""}
          onChange={(e) => set(e.target.value)}
        />
      </Field>
      <Button
        type="button"
        aria-label={(shown ? "隐藏" : "显示") + label}
        size="icon"
        variant="ghost"
        className="absolute right-0 bottom-0"
        onClick={() => show(!shown)}
      >
        {shown ? <EyeOff /> : <Eye />}
      </Button>
    </div>
  )
}
export function ChannelPage({
  channel,
  ...props
}: Props & { channel: Channel }) {
  const { data, reload, loading } = useResource<Notifications>(
    props,
    notifications
  )
  const original =
    data?.email.server_default && !data.fallback && channel === "email"
      ? { ...data.email, server_default: false }
      : data?.[channel]
  const [draft, setDraft] = useState<Draft>()
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<{
    success: boolean
    message: string
  }>()
  const [error, setError] = useState("")
  const [notice, setNotice] = useState("")
  const n: Draft | undefined = draft ?? original
  const dirty = !!draft && JSON.stringify(draft) !== JSON.stringify(original)
  const email = channel === "email"
  const title = labels[channel]
  const url = notifications + "/" + channel
  const update = (patch: Partial<Draft>) => {
    if (n) setDraft({ ...n, ...patch })
    setTestResult(undefined)
    setNotice("")
    setError("")
  }
  const back = base + "?section=notifications"
  async function testEmail() {
    if (!original?.enabled || dirty || saving || testing) return
    setTesting(true)
    setTestResult(undefined)
    setNotice("")
    try {
      await request(url + "/test", {
        method: "POST",
        token: props.token,
        body: { version: original.version },
      })
      setTestResult({
        success: true,
        message: "测试成功，邮件服务器已接受测试邮件。",
      })
    } catch (e) {
      if (e instanceof ApiError && e.status === 401)
        props.onExpired(props.token)
      else
        setTestResult({
          success: false,
          message:
            e instanceof ApiError
              ? e.code === "DELIVERY_FAILED"
                ? "发送失败，请检查 SMTP 地址、加密方式和账号凭据。"
                : e.message
              : "无法确认发送结果，请检查收件箱后再试。",
        })
    } finally {
      setTesting(false)
    }
  }
  async function save() {
    if (!draft || saving || !dirty) return
    setSaving(true)
    setError("")
    try {
      await request(url, {
        method: "PUT",
        token: props.token,
        body: { ...draft, secret_unavailable: undefined },
      })
      setDraft(undefined)
      setNotice("已保存")
      reload()
    } catch (e) {
      if (e instanceof ApiError && e.status === 401)
        props.onExpired(props.token)
      else setError(mutationFailure(e).message)
    } finally {
      setSaving(false)
    }
  }
  function field(
    key: keyof Draft,
    label: string,
    type = "text",
    required = true
  ) {
    return (
      <Field label={label}>
        <Input
          type={type}
          autoComplete="off"
          required={required && n?.enabled}
          maxLength={250}
          value={String(n?.[key] ?? "")}
          onChange={(e) => update({ [key]: e.target.value })}
        />
      </Field>
    )
  }
  function numeric(
    key: "ttl" | "port" | "length",
    label: string,
    min: number,
    max: number,
    step = 1
  ) {
    return (
      <Field label={label}>
        <Input
          type="number"
          required={n?.enabled}
          min={min}
          max={max}
          step={step}
          value={n?.[key] || ""}
          onChange={(e) => update({ [key]: Number(e.target.value) })}
        />
      </Field>
    )
  }
  return (
    <form
      autoComplete="off"
      noValidate={!n?.enabled}
      className="@container/channel flex min-h-0 min-w-0 flex-1 flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        void save()
      }}
    >
      {dirty && <UnsavedChanges settings saving={saving} />}
      <PageHeader
        className="border-b pb-4"
        title={
          <>
            {email ? <Mail /> : <MessageSquare />}
            {title}
          </>
        }
      >
        <HeaderButton asChild>
          <PageLink href={back}>
            <ArrowLeft className="hidden @sm/channel:block" />
            返回
          </PageLink>
        </HeaderButton>
        <HeaderButton
          variant="default"
          type="submit"
          disabled={!dirty || saving}
        >
          {saving ? "保存中…" : "保存"}
        </HeaderButton>
      </PageHeader>
      {error && (
        <div className="flex items-center justify-between gap-2">
          <Note error={error} />
          <Button
            size="sm"
            variant="outline"
            type="button"
            onClick={() => {
              setDraft(undefined)
              setError("")
              reload()
            }}
          >
            放弃并刷新
          </Button>
        </div>
      )}
      {notice && (
        <span role="status" className="text-sm text-muted-foreground">
          {notice}
        </span>
      )}
      <div
        data-settings-scroll=""
        className="min-h-0 [scrollbar-gutter:stable] overflow-y-auto overscroll-contain px-px pb-4"
      >
        {loading}
        {data && n && (
          <fieldset
            disabled={saving || (email && testing)}
            className="surface mx-auto max-w-3xl min-w-0 divide-y overflow-hidden"
          >
            <div className="grid gap-4 p-4 @lg/channel:p-5">
              <Toggle
                label={email ? "启用邮件通知器" : "启用短信提供商设置"}
                hint={
                  email
                    ? "用于邮箱验证、账号激活和密码找回。"
                    : "用于个人中心手机号验证。短信登录、手机号注册和短信找回密码需在「登录与注册」中分别开启。"
                }
                checked={n.enabled}
                onChange={(enabled) =>
                  update({
                    enabled,
                    server_default:
                      email &&
                      enabled &&
                      data.fallback &&
                      !n.host &&
                      !n.username &&
                      !n.from,
                  })
                }
              />
              {email && data.fallback && (
                <Toggle
                  label="沿用服务端邮件配置"
                  checked={n.server_default}
                  hint="保存后将清除自定义的 SMTP 配置。"
                  onChange={(server_default) => {
                    update({ server_default, enabled: true })
                    setError("")
                    setNotice("")
                  }}
                />
              )}
            </div>
            {!n.server_default && (
              <div className="grid min-w-0 gap-4 p-4 @lg/channel:p-5">
                <div className="grid min-w-0 gap-4 @lg/channel:grid-cols-2">
                  {email ? (
                    <>
                      {field("username", "用户名", "text", false)}
                      {field("from", "发信地址", "email")}
                      {field("name", "显示名称", "text", false)}
                      {field("host", "SMTP 服务器地址")}
                      {numeric("port", "端口号", 1, 65535)}
                      <Field label="加密方式">
                        <Choose
                          value={n.mode}
                          onChange={(e) => update({ mode: e.target.value })}
                        >
                          <option value="tls">SSL / TLS</option>
                          <option value="starttls">STARTTLS</option>
                          {data.local && (
                            <option value="local">不加密（仅本机测试）</option>
                          )}
                        </Choose>
                      </Field>
                    </>
                  ) : (
                    <>
                      <Field label="提供商">
                        <Choose
                          value={n.provider}
                          onChange={(e) => {
                            const provider = e.target.value
                            update({
                              provider,
                              region:
                                provider === "tencent"
                                  ? "ap-guangzhou"
                                  : "cn-hangzhou",
                              international: false,
                              access_id: "",
                              secret: "",
                              clear_secret: false,
                            })
                          }}
                        >
                          <option value="aliyun">阿里云</option>
                          <option value="pnvs">阿里云号码认证</option>
                          <option value="tencent">腾讯云</option>
                        </Choose>
                      </Field>
                      {field("region", "地域")}
                      {numeric(
                        "ttl",
                        "验证码有效期（秒）",
                        60,
                        900,
                        n.provider === "pnvs" ? 60 : 1
                      )}
                      {numeric("length", "验证码长度", 4, 8)}
                      {n.provider === "tencent" &&
                        field("app_id", "短信应用 ID")}
                      {field("signature", "短信签名")}
                      {field("template", "短信模板 ID")}
                    </>
                  )}
                </div>
                {!email && (
                  <p className="text-xs leading-5 text-muted-foreground">
                    {n.provider === "pnvs"
                      ? "使用含 code 和 min 的模板，有效期按整分钟填写，仅支持中国大陆号码。"
                      : n.provider === "tencent"
                        ? "使用只有一个验证码参数的短信模板。"
                        : "使用包含 code 参数的验证码模板。"}
                  </p>
                )}
                {!email && n.provider !== "pnvs" && (
                  <>
                    <Toggle
                      label="启用国际及港澳台短信"
                      checked={n.international}
                      onChange={(international) => update({ international })}
                    />
                    {n.international && (
                      <div className="grid gap-4 @lg/channel:grid-cols-2">
                        {field("global_signature", "国际短信签名")}
                        {field("global_template", "国际短信模板 ID")}
                      </div>
                    )}
                  </>
                )}
                {n.secret_unavailable && !n.clear_secret && (
                  <p role="alert" className="text-sm text-destructive">
                    {email
                      ? "原邮箱授权码无法读取，其他设置已保留。请在下方重新填写密码或授权码并保存。"
                      : "原短信凭据无法读取，其他设置已保留。请在下方重新填写两项服务商凭据并保存。"}
                    无需另配服务器密钥。
                  </p>
                )}
                {data.can_store_keys && !n.clear_secret && (
                  <div className="grid gap-4 @lg/channel:grid-cols-2">
                    {!email && (
                      <SecretField
                        label={
                          n.provider === "tencent"
                            ? "Secret ID"
                            : "AccessKey ID"
                        }
                        stored={n.has_secret && !n.secret_unavailable}
                        value={n.access_id ?? ""}
                        set={(access_id) => update({ access_id })}
                      />
                    )}
                    <SecretField
                      label={
                        email
                          ? "密码或授权码"
                          : n.provider === "tencent"
                            ? "Secret Key"
                            : "AccessKey Secret"
                      }
                      stored={n.has_secret && !n.secret_unavailable}
                      value={n.secret ?? ""}
                      set={(secret) => update({ secret })}
                    />
                  </div>
                )}
                {!data.can_store_keys && (
                  <p className="text-sm text-muted-foreground">
                    服务端暂时无法加密凭据，请检查应用密钥配置。
                  </p>
                )}
                {n.has_secret && (
                  <Toggle
                    label="清除已保存的凭据"
                    checked={!!n.clear_secret}
                    onChange={(clear_secret) =>
                      update({ clear_secret, secret: "", access_id: "" })
                    }
                  />
                )}
              </div>
            )}
            <div className="flex flex-wrap items-center gap-3 p-4 @lg/channel:p-5">
              <Button
                type="button"
                variant="outline"
                disabled={
                  !n.enabled || n.secret_unavailable || dirty || testing
                }
                onClick={() => (email ? void testEmail() : setTesting(true))}
              >
                {email ? (testing ? "发送中…" : "测试邮箱") : "测试短信"}
              </Button>
              <span
                role={testResult && !testResult.success ? "alert" : "status"}
                className={
                  "min-w-0 flex-1 text-xs wrap-anywhere " +
                  (testResult
                    ? testResult.success
                      ? "text-emerald-700 dark:text-emerald-400"
                      : "text-destructive"
                    : "text-muted-foreground")
                }
              >
                {testResult?.message ??
                  (dirty
                    ? "请先保存当前修改。"
                    : n.secret_unavailable
                      ? "更新凭据后可发送测试消息。"
                      : !n.enabled
                        ? "启用并保存后可发送测试消息。"
                        : email
                          ? n.server_default
                            ? "向服务端配置的发信地址发送一封测试邮件。"
                            : "向 " + n.from + " 发送一封测试邮件。"
                          : "仅使用已保存的配置发送。")}
              </span>
            </div>
          </fieldset>
        )}
      </div>
      {!email && testing && original && (
        <SmsTestDialog
          {...props}
          url={url}
          version={original.version}
          close={() => setTesting(false)}
          done={() => {
            setTesting(false)
            setNotice("测试消息已提交，请检查收件情况。")
          }}
        />
      )}
    </form>
  )
}
function SmsTestDialog({
  token,
  onExpired,
  url,
  version,
  close,
  done,
}: Props & {
  url: string
  version: number
  close: () => void
  done: () => void
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  async function send(destination: string) {
    setBusy(true)
    setError("")
    try {
      await request(url + "/test", {
        method: "POST",
        token,
        body: { destination, version },
      })
      done()
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onExpired(token)
      else
        setError(
          e instanceof ApiError
            ? e.message
            : "无法确认发送结果，请先检查收件情况。"
        )
    } finally {
      setBusy(false)
    }
  }
  return (
    <RecordDialog title="测试短信" busy={busy} onClose={close}>
      <RecordForm
        busy={busy}
        dirty={false}
        error={error}
        submitLabel="确认发送"
        onCancel={close}
        onSubmit={(e) => {
          e.stopPropagation()
          e.preventDefault()
          void send(
            String(new FormData(e.currentTarget).get("destination")).trim()
          )
        }}
      >
        <Field label="接收手机号">
          <Input name="destination" type="tel" required maxLength={32} />
        </Field>
        <p className="text-xs text-muted-foreground">
          将向该号码发送一条测试短信，短信服务商可能收取费用。
        </p>
      </RecordForm>
    </RecordDialog>
  )
}
