import { useRef, useState } from "react"
import { Input } from "@/components/ui/input"
import type { DictionaryOption } from "@/lib/api"
import { AuthField } from "./auth-field"
import { EmailCode } from "./email-code"

export function EmailFields({
  purpose,
  domains,
  busy,
}: {
  purpose: "register" | "recover"
  domains: DictionaryOption[]
  busy: boolean
}) {
  const address = useRef<HTMLInputElement>(null)
  const [local, setLocal] = useState("")
  const [domain, setDomain] = useState(domains[0]?.value ?? "")
  const register = purpose === "register"
  const email = register ? local.trim() + "@" + domain : local.trim()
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
      <div className="grid gap-2 text-sm font-medium">
        <label htmlFor="email-local">
          {register ? "邮箱" : "已验证的邮箱"}
        </label>
        <div className="flex gap-2">
          <Input
            ref={address}
            id="email-local"
            type={register ? "text" : "email"}
            value={local}
            onChange={(e) => setLocal(e.target.value)}
            placeholder={register ? "邮箱前缀" : "请输入完整邮箱"}
            maxLength={register ? 64 : 254}
            required
            pattern={register ? "[^@ ]+" : undefined}
          />
          {register && (
            <select
              aria-label="邮箱后缀"
              className="max-w-1/2 rounded-lg border border-input bg-background px-2"
              required
              value={domain}
              onChange={(e) => setDomain(e.target.value)}
            >
              {domains.map((d) => (
                <option key={d.value} value={d.value}>
                  {d.label}
                </option>
              ))}
            </select>
          )}
        </div>
      </div>
      <input type="hidden" name="email" value={email} />
      <EmailCode
        key={email}
        validate={() => address.current?.reportValidity() ?? false}
        purpose={purpose}
        email={email}
        disabled={
          busy ||
          !local.trim() ||
          (register && (!domain || local.includes("@")))
        }
      />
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
  )
}
