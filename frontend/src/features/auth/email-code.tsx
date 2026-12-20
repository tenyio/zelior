import { useState, useSyncExternalStore } from "react"
import {
  codeCooldown,
  requestCode,
  subscribeCodeCooldown,
} from "./code-cooldown"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { api, ApiError } from "@/lib/api"

type Props = {
  email: string
  purpose: "register" | "recover" | "bind" | "change-password"
  token?: string
  onExpired?: (token: string) => void
  disabled: boolean
  validate?: () => boolean
}

export function EmailCode({
  email,
  purpose,
  token,
  onExpired,
  disabled,
  validate,
}: Props) {
  const cooldown = useSyncExternalStore(subscribeCodeCooldown, () =>
    codeCooldown(email)
  )
  const [message, setMessage] = useState("")
  async function send() {
    if (disabled || cooldown || (validate && !validate())) return
    setMessage("")
    try {
      const sent = await requestCode(email, () =>
        api.sendEmailCode(email, purpose, token)
      )
      if (!sent) return
      setMessage(
        purpose === "recover"
          ? "如果邮箱已验证，请查收验证码。"
          : "验证码已发送，请查收邮件。"
      )
    } catch (e) {
      if (e instanceof ApiError && e.status === 401 && token && onExpired)
        return onExpired(token)
      setMessage(e instanceof ApiError ? e.message : "发送失败，请稍后重试。")
    }
  }
  return (
    <div className="grid gap-2">
      <div className="flex gap-2">
        <Input
          name={
            purpose === "bind" || purpose === "change-password"
              ? "email_code"
              : "code"
          }
          aria-label="邮箱验证码"
          placeholder="6 位验证码"
          required
          autoComplete="one-time-code"
          inputMode="numeric"
          pattern="[0-9]{6}"
          maxLength={6}
        />
        <Button
          type="button"
          variant="outline"
          disabled={disabled || !!cooldown || !email}
          onClick={() => void send()}
        >
          {cooldown === "sending"
            ? "发送中…"
            : cooldown
              ? `${cooldown} 秒后重发`
              : "获取验证码"}
        </Button>
      </div>
      {message && (
        <p role="status" className="text-xs text-muted-foreground">
          {message}
        </p>
      )}
    </div>
  )
}
