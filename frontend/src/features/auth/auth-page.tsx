import { useUnsavedChanges } from "@/components/shared/unsaved-changes"
import { useEffect, useState, type FormEvent } from "react"
import { CircleAlert, LoaderCircle } from "lucide-react"
import { ThemeSwitch } from "@/components/shared/theme-switch"
import { api, type EmailOptions } from "@/lib/api"
import { authMethods } from "./auth-methods"
import { SMSFields, AuthMethod } from "./sms-fields"
import { EmailFields } from "./email-fields"

import { BrandIcon, BrandImage } from "@/components/shared/brand-icon"
import { Button } from "@/components/ui/button"
import { AuthField } from "./auth-field"

type AuthPageProps = {
  loginLogo?: string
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

const titles = {
  loading: "正在连接",
  unavailable: "暂时无法连接",
  setup: "初始化系统",
  login: "登录开放平台",
  activate: "激活账号",
  recover: "找回密码",
  register: "注册账号",
}

export function AuthPage({
  loginLogo,
  kind,
  busy,
  error,
  notice,
  onSubmit,
  onRetry,
  onSwitch: switchScreen,
}: AuthPageProps) {
  const [options, setOptions] = useState<EmailOptions>()
  useEffect(() => {
    if (kind !== "login") return
    let controller: AbortController
    const load = () => {
      controller?.abort()
      controller = new AbortController()
      const { signal } = controller
      void api
        .emailOptions(signal)
        .then((data) => {
          if (!signal.aborted) setOptions(data)
        })
        .catch(() => {
          if (!signal.aborted) setOptions(undefined)
        })
    }
    load()
    window.addEventListener("focus", load)
    return () => {
      controller.abort()
      window.removeEventListener("focus", load)
    }
  }, [kind])
  const [smsMethod, setSmsMethod] = useState<"login" | "register" | "recover">()
  const methods = authMethods(options)
  const purpose =
    kind === "login" || kind === "register" || kind === "recover"
      ? kind
      : undefined
  const method = purpose && methods[purpose]
  const useSMS = !!method?.sms && (smsMethod === purpose || !method.primary)
  const [modified, setModified] = useState(false)
  const { confirmLeave, prompt } = useUnsavedChanges(
    modified && kind !== "login",
    busy
  )
  function trackChanges(event: FormEvent<HTMLFormElement>) {
    // Authentication drafts stay in the form. Never copy credentials into state.
    const fields = event.currentTarget.elements
    setModified(
      Array.from(fields).some(
        (field) =>
          (field instanceof HTMLInputElement &&
            field.type !== "hidden" &&
            !!field.value) ||
          (field instanceof HTMLSelectElement && field.selectedIndex > 0)
      )
    )
  }
  function onSwitch(next: Parameters<AuthPageProps["onSwitch"]>[0]) {
    setModified(false)
    setSmsMethod(undefined)
    switchScreen(next)
  }
  function returnToLogin() {
    confirmLeave(() => onSwitch("login"))
  }

  const setup = kind === "setup"
  const activate = kind === "activate"
  return (
    <main className="auth-background relative grid min-h-svh grid-cols-1 place-items-center bg-canvas px-4 py-16">
      {prompt}
      <div className="absolute top-4 right-4">
        <ThemeSwitch />
      </div>
      <section aria-labelledby="title" className="w-full max-w-[26rem] min-w-0">
        <div className="mb-6 flex items-center justify-center gap-2.5 text-2xl font-semibold tracking-tight">
          <BrandImage
            sources={loginLogo ? [loginLogo] : []}
            className="max-h-24 w-72 max-w-full object-contain"
            alt="站点标志"
          >
            <BrandIcon /> Zelior
          </BrandImage>
        </div>
        <div className="surface rounded-2xl p-6 shadow-lg shadow-primary/5 sm:p-8">
          <header className="mb-6">
            <h1 id="title" className="text-xl font-semibold tracking-tight">
              {titles[kind]}
            </h1>
            {setup && (
              <p className="mt-2 text-sm leading-6 text-muted-foreground">
                创建首个超级管理员。初始化只需一次，完成后请使用此账号登录。
              </p>
            )}
            {activate && (
              <p className="mt-2 text-sm text-muted-foreground">
                输入账号和一次性激活码，设置登录密码。
              </p>
            )}
          </header>
          {purpose && method?.sms && method.primary && (
            <AuthMethod
              purpose={purpose}
              sms={useSMS}
              busy={busy}
              change={(sms) =>
                confirmLeave(() => {
                  setModified(false)
                  setSmsMethod(sms ? purpose : undefined)
                  switchScreen(purpose)
                })
              }
            />
          )}
          {notice && (
            <p
              role="status"
              className="mb-4 rounded-lg bg-primary/5 p-3 text-sm wrap-anywhere text-primary"
            >
              {notice}
            </p>
          )}
          {error && (
            <p
              role="alert"
              className="mb-4 flex items-start gap-2 rounded-lg bg-destructive/10 p-3 text-sm wrap-anywhere text-destructive"
            >
              <CircleAlert
                className="mt-0.5 size-4 shrink-0"
                aria-hidden="true"
              />
              {error}
            </p>
          )}
          {kind === "loading" && (
            <p
              role="status"
              className="flex items-center gap-2 text-sm text-muted-foreground"
            >
              <LoaderCircle
                className="size-4 motion-safe:animate-spin"
                aria-hidden="true"
              />
              正在检查系统状态…
            </p>
          )}
          {kind === "unavailable" && <Button onClick={onRetry}>重试</Button>}
          {(kind === "register" || kind === "recover") && (
            <form
              key={kind}
              onSubmit={onSubmit}
              onChange={trackChanges}
              aria-busy={busy}
            >
              <fieldset
                disabled={busy}
                className="grid min-w-0 grid-cols-1 gap-4"
              >
                {useSMS && options ? (
                  <SMSFields purpose={kind} options={options.sms} busy={busy} />
                ) : (
                  <EmailFields
                    purpose={kind}
                    busy={busy}
                    domains={options?.domains ?? []}
                  />
                )}
                <Button className="mt-2 h-10" disabled={busy}>
                  {busy && (
                    <LoaderCircle
                      className="motion-safe:animate-spin"
                      aria-hidden="true"
                    />
                  )}
                  {kind === "register" ? "注册" : "重置密码"}
                </Button>
                <Button
                  type="button"
                  variant="ghost"
                  onClick={returnToLogin}
                  disabled={busy}
                >
                  返回登录
                </Button>
              </fieldset>
            </form>
          )}
          {(setup || kind === "login" || activate) && (
            <form
              key={kind}
              onSubmit={onSubmit}
              onChange={kind === "login" ? undefined : trackChanges}
              aria-busy={busy}
            >
              <fieldset
                disabled={busy}
                className="grid min-w-0 grid-cols-1 gap-4"
              >
                {useSMS && options ? (
                  <SMSFields
                    purpose="login"
                    options={options.sms}
                    busy={busy}
                  />
                ) : (
                  <>
                    <AuthField
                      name="username"
                      label={
                        setup
                          ? "超级管理员账号"
                          : activate
                            ? "账号"
                            : "账号或邮箱"
                      }
                      autocomplete="username"
                      maxLength={kind === "login" ? 254 : 64}
                    />
                    {setup && (
                      <AuthField
                        name="display_name"
                        label="显示名称"
                        maxLength={100}
                      />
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
                        autocomplete={
                          setup ? "new-password" : "current-password"
                        }
                        minLength={setup ? 10 : undefined}
                        maxLength={128}
                      />
                    )}
                  </>
                )}
                <Button className="mt-2 h-10 w-full" disabled={busy}>
                  {busy && (
                    <LoaderCircle
                      className="motion-safe:animate-spin"
                      aria-hidden="true"
                    />
                  )}
                  {setup ? "创建超级管理员" : activate ? "激活账号" : "登录"}
                </Button>
                {!setup && (
                  <div className="-mx-1 flex flex-wrap justify-center border-t pt-4 text-muted-foreground">
                    {kind === "login" &&
                      (methods.recover.primary || methods.recover.sms) && (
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
                      onClick={
                        activate ? returnToLogin : () => onSwitch("activate")
                      }
                      disabled={busy}
                    >
                      {activate ? "返回登录" : "激活账号"}
                    </Button>
                    {kind === "login" &&
                      (methods.register.primary || methods.register.sms) && (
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
              </fieldset>
            </form>
          )}
        </div>
      </section>
    </main>
  )
}
