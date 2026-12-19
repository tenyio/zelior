import { useEffect, useState } from "react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { api, ApiError } from "@/lib/api"

type Props = {
  email: string
  purpose: "register" | "recover" | "bind"
  token?: string
  disabled: boolean
}

export function EmailCode({ email, purpose, token, disabled }: Props) {
  const [wait, setWait] = useState(0)
  const [sending, setSending] = useState(false)
  const [message, setMessage] = useState("")
  useEffect(() => {
    if (!wait) return
    const timer = window.setTimeout(() => setWait(wait - 1), 1000)
    return () => window.clearTimeout(timer)
  }, [wait])
  async function send() {
    setSending(true)
    setMessage("")
    try {
      const { interval } = await api.sendEmailCode(email, purpose, token)
      setWait(interval)
      setMessage(
        purpose === "recover"
          ? "如果邮箱已验证，请查收验证码。"
          : "验证码已发送，请查收邮件。"
      )
    } catch (e) {
      setMessage(e instanceof ApiError ? e.message : "发送失败，请稍后重试。")
    } finally {
      setSending(false)
    }
  }
  return (
    <div className="grid gap-2">
      <div className="flex gap-2">
        <Input
          name={purpose === "bind" ? "email_code" : "code"}
          aria-label="邮箱验证码"
          placeholder="6 位邮箱验证码"
          required
          autoComplete="one-time-code"
          inputMode="numeric"
          pattern="[0-9]{6}"
          maxLength={6}
        />
        <Button
          type="button"
          variant="outline"
          disabled={disabled || sending || wait > 0 || !email}
          onClick={() => void send()}
        >
          {sending ? "发送中…" : wait ? `${wait} 秒后重发` : "获取验证码"}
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
