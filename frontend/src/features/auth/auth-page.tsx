import { useEffect, useState, type FormEvent } from "react"
import { api, type EmailOptions } from "@/lib/api"
import { EmailFields } from "./email-fields"

import { BrandIcon } from "@/components/shared/brand-icon"
import { Button } from "@/components/ui/button"
import { AuthField } from "./auth-field"

type AuthPageProps = {
  kind:
    | "loading"
    | "setup"
    | "login"
    | "activate"
    | "register"
    | "recover"
    | "unavailable"
  busy: boolean
  error: string
  notice: string
  onSubmit: (event: FormEvent<HTMLFormElement>) => void
  onRetry: () => void
  onSwitch: (kind: "login" | "activate" | "register" | "recover") => void
}

export function AuthPage({
  kind,
  busy,
  error,
  notice,
  onSubmit,
  onRetry,
  onSwitch,
}: AuthPageProps) {
  const [options, setOptions] = useState<EmailOptions>()
  useEffect(() => {
    if (kind !== "login") return
    const controller = new AbortController()
    const load = () =>
      void api
        .emailOptions(controller.signal)
        .then(setOptions)
        .catch(() => {
          if (!controller.signal.aborted) setOptions(undefined)
        })
    load()
    window.addEventListener("focus", load)
    return () => {
      controller.abort()
      window.removeEventListener("focus", load)
    }
  }, [kind])
  const setup = kind === "setup"
  const activate = kind === "activate"
  return (
    <main className="grid min-h-svh place-items-center bg-muted/40 px-5 py-8">
      <section
        aria-labelledby="title"
        className="w-full max-w-md rounded-2xl border bg-card p-7 shadow-sm sm:p-9"
      >
        <div className="mb-5 flex items-center gap-2 text-sm font-semibold">
          <BrandIcon />
          Zelior
        </div>
        <h1 id="title" className="mb-5 text-2xl font-semibold">
          {setup
            ? "初始化系统"
            : activate
              ? "激活账号"
              : kind === "register"
                ? "注册账号"
                : kind === "recover"
                  ? "找回密码"
                  : "开放平台"}
        </h1>
        {notice && (
          <p role="status" className="mb-4 text-sm text-muted-foreground">
            {notice}
          </p>
        )}
        {error && (
          <p role="alert" className="mb-4 text-sm text-destructive">
            {error}
          </p>
        )}
        {kind === "loading" && (
          <p role="status" className="text-sm text-muted-foreground">
            正在连接后端…
          </p>
        )}
        {kind === "unavailable" && <Button onClick={onRetry}>重试</Button>}
        {(kind === "register" || kind === "recover") && (
          <form key={kind} onSubmit={onSubmit} className="grid gap-4">
            <EmailFields
              purpose={kind}
              busy={busy}
              domains={options?.domains ?? []}
            />
            <Button disabled={busy}>
              {kind === "register" ? "注册" : "重置密码"}
            </Button>
            <Button
              type="button"
              variant="ghost"
              onClick={() => onSwitch("login")}
              disabled={busy}
            >
              返回登录
            </Button>
          </form>
        )}
        {(setup || kind === "login" || activate) && (
          <form key={kind} onSubmit={onSubmit} className="grid gap-4">
            <AuthField
              name="username"
              label={
                setup ? "超级管理员账号" : activate ? "账号" : "账号或邮箱"
              }
              autocomplete="username"
              maxLength={kind === "login" ? 254 : 64}
            />
            {setup && (
              <AuthField name="display_name" label="显示名称" maxLength={100} />
            )}
            {activate ? (
              <>
                <AuthField
                  name="code"
                  label="一次性激活码"
                  autocomplete="one-time-code"
                  minLength={26}
                  maxLength={128}
                />
                <AuthField
                  name="initial_password"
                  label="系统初始密码"
                  password
                  autocomplete="off"
                  maxLength={128}
                />
                <AuthField
                  name="new_password"
                  label="个人密码"
                  password
                  autocomplete="new-password"
                  minLength={10}
                  maxLength={128}
                />
                <AuthField
                  name="confirm_password"
                  label="确认个人密码"
                  password
                  autocomplete="new-password"
                  minLength={10}
                  maxLength={128}
                />
              </>
            ) : (
              <AuthField
                name="password"
                label="密码"
                password
                autocomplete={setup ? "new-password" : "current-password"}
                minLength={setup ? 10 : undefined}
                maxLength={128}
              />
            )}
            <Button className="mt-2 w-full" disabled={busy}>
              {setup ? "创建超级管理员" : activate ? "激活账号" : "登录"}
            </Button>
            {!setup && (
              <div className="flex flex-wrap justify-center">
                {kind === "login" && options?.available && (
                  <Button
                    type="button"
                    variant="ghost"
                    onClick={() => onSwitch("recover")}
                    disabled={busy}
                  >
                    忘记密码
                  </Button>
                )}
                <Button
                  type="button"
                  variant="ghost"
                  onClick={() => onSwitch(activate ? "login" : "activate")}
                  disabled={busy}
                >
                  {activate ? "返回登录" : "激活账号"}
                </Button>
                {kind === "login" && options?.registration && (
                  <Button
                    type="button"
                    variant="link"
                    onClick={() => onSwitch("register")}
                    disabled={busy}
                  >
                    注册账号
                  </Button>
                )}
              </div>
            )}
          </form>
        )}
      </section>
    </main>
  )
}
