import { useId, useState, type FormEvent } from "react"
import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { EmailCode } from "@/features/auth/email-code"
import { api, ApiError, type Account, type DictionaryOption } from "@/lib/api"
import { PhoneCode } from "./personal-files"

export type Contact = "email" | "phone"

export function ContactField({
  label,
  value,
  required,
  onEdit,
}: {
  label: string
  value?: string
  required?: boolean
  onEdit: () => void
}) {
  const id = useId()
  return (
    <div className="grid min-w-0 gap-2 text-sm">
      <label htmlFor={id} className="font-medium">
        {label}
        {required && (
          <span aria-hidden className="text-destructive">
            {" "}
            *
          </span>
        )}
      </label>
      <div className="relative">
        <Input
          id={id}
          value={value ?? ""}
          readOnly
          placeholder="未设置"
          className="truncate bg-muted/40 pr-16"
        />
        <Button
          type="button"
          aria-label={"修改" + label}
          variant="ghost"
          size="sm"
          className="absolute top-1/2 right-1 h-7 -translate-y-1/2 text-primary"
          onClick={onEdit}
        >
          修改
        </Button>
      </div>
    </div>
  )
}

export function ContactDialog({
  kind,
  account,
  token,
  domains,
  sms,
  onExpired,
  onClose,
  onSaved,
}: {
  kind: Contact
  account: Account
  token: string
  domains?: DictionaryOption[]
  sms?: boolean
  onExpired: (token: string) => void
  onClose: () => void
  onSaved: (account: Account) => void
}) {
  const email = kind === "email"
  const current = (email ? account.email : account.phone_number) ?? ""
  const verified = email ? account.email_verified : account.phone_verified
  const [value, setValue] = useState(current)
  const [code, setCode] = useState("")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const next = email ? value.trim().toLowerCase() : value.trim()
  const changed = next !== (email ? current.toLowerCase() : current)
  const domain = next.split("@")[1]
  const matches = domains?.some((item) => item.value.toLowerCase() === domain)
  const validEmail = /^[^@\s]{1,64}@[^@\s]+$/.test(next) && matches
  const validPhone =
    !next ||
    (/^\+?[0-9][0-9 ()-]*[0-9]$/.test(next) &&
      /^\d{7,15}$/.test(next.replace(/\D/g, "")))
  const verifyPhone = !!sms && !!next && (changed || !verified)
  const canSave = email
    ? validEmail && (changed || !verified)
    : !!account.email &&
      sms !== undefined &&
      validPhone &&
      (changed || verifyPhone) &&
      (!verifyPhone || code.length >= 4)
  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!canSave || busy) return
    const fields = new FormData(event.currentTarget)
    setBusy(true)
    setError("")
    try {
      const updated = await api.updateProfile(
        token,
        email
          ? {
              email: next,
              current_password: String(fields.get("current_password") ?? ""),
              email_code: String(fields.get("email_code") ?? ""),
            }
          : { phone_number: next, ...(verifyPhone && { phone_code: code }) }
      )
      onSaved(updated)
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onExpired(token)
      else
        setError(
          e instanceof ApiError ? e.message : "无法确认保存结果，请刷新后查看。"
        )
    } finally {
      setBusy(false)
    }
  }
  return (
    <RecordDialog
      title={email ? "修改电子邮箱" : "修改手机号"}
      busy={busy}
      onClose={onClose}
      className="sm:max-w-md"
    >
      <RecordForm
        busy={busy}
        error={error}
        submitDisabled={!canSave}
        onSubmit={save}
        onCancel={onClose}
        submitLabel="确认修改"
      >
        <label className="grid gap-2 text-sm font-medium">
          <span>
            {email ? "新电子邮箱" : "新手机号"}
            {email && (
              <span aria-hidden className="text-destructive">
                {" "}
                *
              </span>
            )}
          </span>
          <Input
            type={email ? "email" : "tel"}
            autoComplete={email ? "email" : "tel"}
            required={email}
            maxLength={email ? 254 : 32}
            value={value}
            placeholder={email ? "请输入完整邮箱地址" : "请输入手机号"}
            onChange={(e) => {
              setValue(e.target.value)
              setCode("")
              setError("")
            }}
          />
        </label>
        {email ? (
          <>
            {!domains ? (
              <p role="status" className="text-sm text-muted-foreground">
                暂未获取到允许的邮箱域名，请稍后重试。
              </p>
            ) : domain && !matches && (changed || !verified) ? (
              <p role="status" className="text-sm text-destructive">
                该邮箱域名不在允许列表中。
              </p>
            ) : null}
            <div className="grid gap-2 text-sm">
              <span className="font-medium">
                邮箱验证码{" "}
                <span aria-hidden className="text-destructive">
                  *
                </span>
              </span>
              <EmailCode
                purpose="bind"
                token={token}
                onExpired={onExpired}
                email={next}
                disabled={busy || !canSave}
                key={next}
              />
            </div>
            <label className="grid gap-2 text-sm font-medium">
              <span>
                验证密码{" "}
                <span aria-hidden className="text-destructive">
                  *
                </span>
              </span>
              <Input
                type="password"
                required
                name="current_password"
                autoComplete="current-password"
                maxLength={128}
                placeholder="请输入当前登录密码"
              />
            </label>
          </>
        ) : !account.email ? (
          <p role="status" className="text-sm text-muted-foreground">
            请先绑定电子邮箱，再修改手机号。
          </p>
        ) : verifyPhone && validPhone ? (
          <PhoneCode
            required
            key={next}
            phone={next}
            token={token}
            code={code}
            set={setCode}
            onExpired={onExpired}
          />
        ) : (
          <p className="text-xs text-muted-foreground">
            {sms === undefined
              ? "暂未获取到短信服务状态。"
              : !next && current
                ? "保存后将解除原手机号绑定。"
                : !validPhone
                  ? "请输入有效的手机号。"
                  : sms
                    ? "更换手机号需要验证新号码。"
                    : "未启用短信服务，手机号仅用作联系方式。"}
          </p>
        )}
      </RecordForm>
    </RecordDialog>
  )
}
