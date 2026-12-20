import { useState, useSyncExternalStore } from "react"
import { KeyRound, Mail, MessageSquareText } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { api, ApiError, type SMSOptions } from "@/lib/api"
import { AuthField } from "./auth-field"
import {
  codeCooldown,
  requestCode,
  subscribeCodeCooldown,
  smsRecipient,
} from "./code-cooldown"

const methods = {
  login: ["登录方式", "密码登录", "短信登录"],
  register: ["注册方式", "邮箱注册", "手机号注册"],
  recover: ["找回方式", "邮箱找回", "短信找回"],
} as const
type Purpose = keyof typeof methods

export function AuthMethod({
  purpose,
  sms,
  busy,
  change,
}: {
  purpose: Purpose
  sms: boolean
  busy: boolean
  change: (value: boolean) => void
}) {
  const [label, primary, smsLabel] = methods[purpose]
  return (
    <div
      role="group"
      aria-label={label}
      className="mb-5 grid grid-cols-2 gap-1 rounded-lg bg-muted p-1"
    >
      {[false, true].map((phone) => {
        const Icon = phone
          ? MessageSquareText
          : purpose === "login"
            ? KeyRound
            : Mail
        return (
          <button
            key={String(phone)}
            type="button"
            className="flex min-h-9 items-center justify-center gap-1.5 rounded-md text-sm font-medium text-muted-foreground transition-colors hover:text-foreground aria-pressed:bg-background aria-pressed:text-foreground aria-pressed:shadow-xs"
            aria-pressed={sms === phone}
            disabled={busy}
            onClick={() => {
              if (sms !== phone) change(phone)
            }}
          >
            <Icon className="size-4" aria-hidden="true" />
            {phone ? smsLabel : primary}
          </button>
        )
      })}
    </div>
  )
}

export function SMSFields({
  purpose,
  options,
  busy,
}: {
  purpose: Purpose
  options: SMSOptions
  busy: boolean
}) {
  const [raw, setRaw] = useState("")
  const recipient = smsRecipient(raw)
  const valid =
    /^\+861[3-9]\d{9}$/.test(recipient) ||
    (options.international && /^\+(?!86)[1-9]\d{6,14}$/.test(recipient))
  const register = purpose === "register"
  return (
    <>
      {register && (
        <AuthField
          name="username"
          label="账号（不含 @）"
          autocomplete="username"
          maxLength={64}
        />
      )}
      <label className="grid min-w-0 gap-2 text-sm font-medium">
        {purpose === "recover" ? "已验证的手机号" : "手机号"}
        <Input
          name="phone"
          type="tel"
          inputMode="tel"
          autoComplete="tel"
          required
          maxLength={32}
          value={raw}
          onChange={(e) => setRaw(e.target.value)}
          className="h-10 px-3"
          placeholder={
            options.international
              ? "国际号码请填写 +区号"
              : "请输入中国大陆手机号"
          }
        />
      </label>
      <SMSCode
        key={recipient}
        phone={recipient}
        purpose={purpose}
        disabled={busy || !valid}
        length={options.length}
      />
      {purpose !== "login" && (
        <>
          <AuthField
            name="password"
            label={register ? "登录密码" : "新密码"}
            password
            autocomplete="new-password"
            minLength={10}
            maxLength={128}
          />
          <AuthField
            name="confirm_password"
            label="确认密码"
            password
            autocomplete="new-password"
            minLength={10}
            maxLength={128}
          />
        </>
      )}
    </>
  )
}

function SMSCode({
  phone,
  purpose,
  disabled,
  length,
}: {
  phone: string
  purpose: Purpose
  disabled: boolean
  length: number
}) {
  const cooldown = useSyncExternalStore(subscribeCodeCooldown, () =>
    codeCooldown(phone)
  )
  const [error, setError] = useState("")
  const [notice, setNotice] = useState("")
  async function send() {
    if (disabled || cooldown) return
    setError("")
    setNotice("")
    try {
      if (await requestCode(phone, () => api.sendSMSCode(phone, purpose)))
        setNotice(
          purpose === "login"
            ? "若该手机号已绑定且可登录，请查收短信。"
            : purpose === "recover"
              ? "若该手机号已验证且账号可用，请查收重置密码的短信。"
              : "验证码已发送，请查收短信。"
        )
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "短信发送失败，请稍后再试。")
    }
  }
  return (
    <div className="grid gap-2">
      <label htmlFor="sms-code" className="text-sm font-medium">
        短信验证码
      </label>
      <div className="flex min-w-0 gap-2">
        <Input
          name="code"
          id="sms-code"
          required
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern={"[0-9]{" + length + "}"}
          minLength={length}
          maxLength={length}
          placeholder={length + " 位验证码"}
          className="h-10 min-w-0 px-3"
        />
        <Button
          type="button"
          className="h-10 shrink-0"
          variant="outline"
          disabled={disabled || !!cooldown}
          onClick={() => void send()}
        >
          {cooldown === "sending"
            ? "发送中…"
            : cooldown
              ? cooldown + " 秒后重发"
              : "获取验证码"}
        </Button>
      </div>
      {error && (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      )}
      {notice && (
        <p role="status" className="text-xs text-muted-foreground">
          {notice}
        </p>
      )}
    </div>
  )
}
