import { authSettings, defaults, type ThemeSettings } from "@/lib/themes"
import { ThemeProvider } from "@/providers/theme-provider"
import { lazy, useCallback, useEffect, useRef, useState, type FormEvent } from "react"

import { ModuleBoundary } from "@/components/module-boundary"
import { Button } from "@/components/ui/button"
import { AccountDialogs } from "@/features/auth/account-dialogs"
import { AuthPage } from "@/features/auth/auth-page"
import { personalPages, settingsSections } from "@/features/settings/settings-navigation"

import { Workspace } from "@/features/workspace/workspace"
import { DefaultPageSizeContext } from "@/hooks/use-default-page-size"
import {
  api,
  ApiError,
  clearCredentials,
  getToken,
  saveCredentials,
  type Account,
  type PermissionAccess,
} from "@/lib/api"
import { siteTitle, type SiteInfo } from "@/lib/brand"
import { siteLocation } from "@/lib/site-location"
import { consoleNavigation } from "@/lib/console-menu"
import { revokedScopes, watchAccess } from "@/lib/access-watch"
import { onAccessDenied } from "@/lib/http"
import { navigateToPage, requestPageLeave, usePageLocation } from "@/lib/page-location"
import { adminNavigation, workspaceNavigation } from "@/routes/admin-routes"

const AdminLayout = lazy(() =>
  import("@/components/layout/admin-layout").then((m) => ({ default: m.AdminLayout }))
)
const HomeRoute = lazy(() => import("@/features/home/home-route"))
const pagePaths = new Set([
  "/login", "/setup", "/register", workspaceNavigation.href,
  ...adminNavigation.map(page => page.href),
  ...personalPages.map(page => page.href),
])
const Messages = lazy(() => import("@/features/settings/messages"))
const UserSettings = lazy(() =>
  import("@/features/settings/user-settings").then((m) => ({ default: m.UserSettings }))
)

// Do not offer a theme change until the server has returned its policy.
const pendingTheme = {
  ...defaults,
  console: { ...defaults.console, allow_appearance: false, allow_theme: false },
}

type Screen =
  | { kind: "loading" | "setup" | "login" | "activate" | "register" | "recover" | "unavailable" }
  | { kind: "account"; account: Account; token: string }

function message(error: unknown) {
  return error instanceof ApiError
    ? error.message
    : "无法连接后端，请确认 Go 服务已启动。"
}

// The token check avoids an earlier response clearing a newly signed-in session.
function clearIfCurrent(token: string) {
  if (getToken() === token) clearCredentials()
}

export function App() {
  const [themeDraftToken, setThemeDraftToken] = useState<string>()
  const [siteInfo, setSiteInfo] = useState<SiteInfo>()
  const [loginLogo, setLoginLogo] = useState<string>()
  const [siteTheme, setSiteTheme] = useState<ThemeSettings>()
  const [screen, setScreen] = useState<Screen>({ kind: "loading" })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const [notice, setNotice] = useState("")
  const [attempt, setAttempt] = useState(0)
  const [accountAction, setAccountAction] = useState<"password" | "logout">()
  const [pathname] = usePageLocation().split("#", 2)
  const { home, requestedHref } = siteLocation(pathname, screen.kind === "account")
  const accessSync = useRef<ReturnType<typeof watchAccess> | undefined>(undefined)
  const [accessResult, setAccessResult] = useState<{
    token: string
    access?: PermissionAccess
    revoked?: Record<string, number>
    error?: string
  }>()
  const token = screen.kind === "account" ? screen.token : undefined
  const menu = token && accessResult?.token === token ? accessResult : undefined
  const access = menu?.access
  const uiSettings = access?.ui_settings
  const allowed = access?.is_super_admin === true || access?.can_access_console === true
  const can = (permission: string) =>
    access?.is_super_admin === true ||
    (permission !== "open:application:manage" && access?.permissions.includes(permission) === true)
  const { nodes, pages } = consoleNavigation(
    adminNavigation,
    allowed ? access?.permissions ?? [] : [],
    access?.is_super_admin === true,
    uiSettings?.home_enabled,
    requestedHref
  )
  const canEnter = access?.is_super_admin === true || nodes.length > 0
  // A remote homepage switch must not unmount an existing unsaved editor.
  // Never retain it across sign-in or a loss of administrator privileges.
  const retainedTheme = token && themeDraftToken === token && access?.is_super_admin && !uiSettings?.home_enabled
    ? adminNavigation.find(page => page.id === "theme" && page.href === requestedHref)
    : undefined
  const activePage = pages.find((page) => page.href === requestedHref) ?? retainedTheme
  const settings = token && !home
    ? personalPages.find((section) => section.href === requestedHref) ??
      (access && !canEnter ? settingsSections[0] : undefined)
    : undefined
  const knownPage = home || pagePaths.has(requestedHref)
  const activeHref = !knownPage ? "" : home ? "/" :
    settings?.href ??
    activePage?.href ??
    (canEnter ? workspaceNavigation.href : "")
  const Page = activePage?.Page
  const scope = activePage?.permission.split(":").slice(0, 2).join(":")

  const pageTitle = home ? undefined : screen.kind === "account"
    ? settings?.label ?? activePage?.label ?? (canEnter ? workspaceNavigation.label : undefined)
    : ({login:"登录",register:"注册",setup:"初始化",activate:"激活账号",recover:"找回密码",loading:"",unavailable:""})[screen.kind]
  const title = siteTitle(siteInfo, pageTitle)
  useEffect(() => { document.title = title }, [title])
  const favicon = siteInfo?.favicon
  useEffect(() => {
    if (!favicon) return
    const icon = document.createElement("link")
    icon.rel = "icon"
    icon.href = favicon
    document.head.append(icon)
    return () => icon.remove()
  }, [favicon])

  const refreshAccess = useCallback(() => accessSync.current?.refresh(), [])

  useEffect(() => {
    if (activeHref && activeHref !== pathname) {
      const search = activeHref === requestedHref ? location.search : ""
      navigateToPage(activeHref + search, true)
    }
  }, [activeHref, pathname, requestedHref])

  useEffect(() => {
    const controller = new AbortController()
    const token = getToken()
    async function bootstrap() {
      try {
        const { initialized, theme, login_logo, site } = await api.setupStatus(controller.signal)
        if (controller.signal.aborted) return
        setSiteTheme(authSettings(theme))
        setLoginLogo(login_logo)
        setSiteInfo(site)
        const account =
          initialized && token
            ? await api.account(token, controller.signal)
            : undefined
        if (controller.signal.aborted) return
        if (account && token) setScreen({ kind: "account", account, token })
        else setScreen({ kind: initialized ? "login" : "setup" })
      } catch (reason) {
        if (controller.signal.aborted) return
        if (token && reason instanceof ApiError && reason.status === 401) {
          clearIfCurrent(token)
          setNotice(window.location.pathname === "/" ? "" : "会话已失效，请重新登录。")
          setScreen({ kind: "login" })
        } else {
          setError(message(reason))
          setScreen({ kind: "unavailable" })
        }
      }
    }
    void bootstrap()
    return () => controller.abort()
  }, [attempt])

  const endSession = useCallback((token: string, text: string) => {
    clearIfCurrent(token)
    setAccountAction(undefined)
    setScreen((current) =>
      current.kind === "account" && current.token !== token
        ? current
        : { kind: "login" }
    )
    setNotice(text)
  }, [])

  const sessionExpired = useCallback(
    (token: string) => {
      endSession(token, "会话已失效，请重新登录。")
    },
    [endSession]
  )

  useEffect(() => {
    if (!token) return
    const controller = new AbortController()
    const { signal } = controller
    function apply(access: PermissionAccess) {
      if (!token || signal.aborted) return
      setAccessResult(previous => ({
        token, access,
        revoked: revokedScopes(previous?.token === token ? previous : undefined, access),
      }))
      setSiteTheme(access.ui_settings?.theme)
      setLoginLogo(access.ui_settings?.brand?.login_logo)
      setSiteInfo(access.ui_settings?.site)
    }
    const sync = watchAccess(
      token, "", signal, apply, sessionExpired,
      (reason) => setAccessResult({ token, error: message(reason) }),
      () => document.hidden
    )
    accessSync.current = sync
    window.addEventListener("focus", sync.focus)
    document.addEventListener("visibilitychange", sync.focus)
    const unsubscribe = onAccessDenied(token, sync.refresh)
    return () => {
      accessSync.current = undefined
      unsubscribe()
      window.removeEventListener("focus", sync.focus)
      document.removeEventListener("visibilitychange", sync.focus)
      controller.abort()
    }
  }, [sessionExpired, token])

  // The homepage can stay open while another tab signs in or changes accounts.
  useEffect(() => {
    if (!home || (screen.kind !== "account" && screen.kind !== "login")) return
    let pending: AbortController | undefined
    function syncSession() {
      pending?.abort()
      if (getToken() === token) {
        if (!token) return
        pending = new AbortController()
        const { signal } = pending
        void api.account(token, signal).then(account => {
          if (!signal.aborted) setScreen(current =>
            current.kind === "account" && current.token === token ? { ...current, account } : current
          )
        }).catch((reason: unknown) => {
          if (!signal.aborted && reason instanceof ApiError && reason.status === 401) sessionExpired(token)
        })
        return
      }
      setScreen({ kind: "loading" })
      setAccessResult(undefined)
      setNotice("")
      setError("")
      setAttempt(n => n + 1)
    }
    window.addEventListener("focus", syncSession)
    window.addEventListener("pageshow", syncSession)
    return () => {
      pending?.abort()
      window.removeEventListener("focus", syncSession)
      window.removeEventListener("pageshow", syncSession)
    }
  }, [home, screen.kind, token, sessionExpired])

  useEffect(() => {
    if (token || screen.kind === "loading" || screen.kind === "unavailable") return
    let controller: AbortController | undefined
    function refreshTheme() {
      controller?.abort()
      controller = new AbortController()
      const { signal } = controller
      void api.setupStatus(signal).then(({ theme, login_logo, site }) => {
        if (signal.aborted) return
        setSiteTheme(authSettings(theme))
        setLoginLogo(login_logo)
        setSiteInfo(site)
      }).catch(() => { /* Keep the last working colors on a transient failure. */ })
    }
    window.addEventListener("focus", refreshTheme)
    return () => {
      controller?.abort()
      window.removeEventListener("focus", refreshTheme)
    }
  }, [screen.kind, token])

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = Object.fromEntries(new FormData(event.currentTarget))
    setBusy(true)
    setNotice("")
    setError("")
    try {
      if (screen.kind === "setup") {
        await api.setup(values)
        setScreen({ kind: "login" })
        setNotice("超级管理员已创建，请登录。")
      } else if (screen.kind === "register" || screen.kind === "recover") {
        if (values.password !== values.confirm_password) {
          setError("两次输入的密码不一致。")
          return
        }
        delete values.confirm_password
        if ("phone" in values) {
          if (screen.kind === "recover") await api.recoverPhone(values)
          else await api.registerPhone(values)
        } else await api.submitEmail(screen.kind, values)
        setScreen({ kind: "login" })
        setNotice(screen.kind === "recover" ? "密码已重置，请重新登录。" :
          "phone" in values ? "注册成功，现在可以使用账号和密码登录。" : "注册成功，请登录。")
      } else if (screen.kind === "activate") {
        if (values.new_password !== values.confirm_password) {
          setError("两次输入的个人密码不一致。")
          return
        }
        delete values.confirm_password
        await api.activate(values)
        setScreen({ kind: "login" })
        setNotice("激活成功，请使用个人密码登录。")
      } else if (screen.kind === "login") {
        const credentials = await api.login(values)
        const account = await api.account(credentials.token)
        saveCredentials(credentials)
        setScreen({ kind: "account", account, token: credentials.token })
      } else if (screen.kind === "account") {
        await api.changePassword(screen.token, values)
        endSession(screen.token, "密码已修改，请重新登录。")
      }
    } catch (reason) {
      if (
        screen.kind === "account" &&
        reason instanceof ApiError &&
        reason.status === 401
      ) {
        endSession(screen.token, "会话已失效，请重新登录。")
      } else if (
        screen.kind === "setup" &&
        reason instanceof ApiError &&
        reason.code === "ALREADY_INITIALIZED"
      ) {
        setScreen({ kind: "login" })
        setNotice("系统已初始化，请登录。")
      } else setError(message(reason))
    } finally {
      setBusy(false)
    }
  }

  async function logout(token: string) {
    setBusy(true)
    setError("")
    try {
      await api.logout(token)
      endSession(token, "已退出登录。")
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401)
        endSession(token, "会话已失效，请重新登录。")
      else setError(message(reason))
    } finally {
      setBusy(false)
    }
  }

  function changeAccountAction(action?: "password" | "logout") {
    setError("")
    setAccountAction(action)
  }

  if (!knownPage) {
    return <main className="grid min-h-dvh place-content-center justify-items-center gap-4">
      <h1 className="text-xl font-semibold">页面不存在</h1><a href="/" className="underline">返回首页</a>
    </main>
  }

  if (screen.kind === "account") {
    if (!access && !settings) {
      return (
        <ThemeProvider accountID={screen.account.id} area="personal" settings={siteTheme}>
          <main className="grid min-h-dvh place-content-center justify-items-center gap-3 text-sm">
            {menu?.error ? <>
              <p role="alert">{menu.error}</p>
              <Button variant="outline" onClick={refreshAccess}>重试</Button>
              <Button variant="ghost" disabled={busy} onClick={() => void logout(screen.token)}>退出登录</Button>
              {error && <p role="alert">{error}</p>}
            </> : <p role="status">正在读取权限…</p>}
          </main>
        </ThemeProvider>
      )
    }
    if (home) {
      return (
        <ThemeProvider accountID={screen.account.id} settings={siteTheme}>
          <ModuleBoundary>
            <HomeRoute info={siteInfo} account={screen.account} canEnter={canEnter} />
          </ModuleBoundary>
        </ThemeProvider>
      )
    }
    const consolePage = (
      <ModuleBoundary
        failureActions={
          <>
            <Button variant="outline" disabled={busy} onClick={() => void logout(screen.token)}>
              {busy ? "正在退出…" : "退出登录"}
            </Button>
            {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
          </>
        }
      >
        <AdminLayout
          isSuperAdmin={access?.is_super_admin === true}
          brand={uiSettings?.brand}
          appName={uiSettings?.app_name ?? "Zelior"}
          navigation={nodes}
          workspace={canEnter ? workspaceNavigation : undefined}
          account={screen.account}
          busy={busy}
          activeHref={activeHref}
          onSettings={() => navigateToPage(settingsSections[0].href)}

          onLogout={() => requestPageLeave(() => changeAccountAction("logout"))}
        >
          {!accountAction && error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          <AccountDialogs
            token={screen.token}
            email={screen.account.email}
            onExpired={sessionExpired}
            action={accountAction}
            busy={busy}
            error={error}
            onClose={() => changeAccountAction()}
            onChangePassword={submit}
            onLogout={() => void logout(screen.token)}
          />
          <ModuleBoundary key={activeHref}>
            {settings?.id === "messages" ? (
              <Messages key={screen.account.id} token={screen.token} username={screen.account.username} onExpired={sessionExpired} />
            ) : settings ? (
              <UserSettings
                section={settings}
                isSuperAdmin={access?.is_super_admin === true}
                account={screen.account}
                token={screen.token}
                onProfileChanged={(account) => {
                  setScreen((current) =>
                    current.kind === "account" && current.token === screen.token && account.version >= current.account.version
                      ? { ...current, account }
                      : current
                  )
                }}
                onExpired={sessionExpired}
                onPassword={() => changeAccountAction("password")}
              />
            ) : activeHref === workspaceNavigation.href ? (
              <Workspace
                key={screen.account.id}
                account={screen.account}
                token={screen.token}
                modules={pages}
                onExpired={sessionExpired}
              />
            ) : Page ? (
              <DefaultPageSizeContext.Provider value={uiSettings?.default_page_size ?? 10}>
                <Page
                  key={scope && menu?.revoked?.[scope]}
                  account={screen.account}
                  accountID={screen.account.id}
                  consolePages={pages}
                  siteInfo={siteInfo}
                  homeDisabled={!!retainedTheme}
                  onThemeDraft={setThemeDraftToken}
                  permissionRevision={access?.revision}
                  token={screen.token}
                  onExpired={sessionExpired}
                  can={can}
                  isSuperAdmin={access?.is_super_admin === true}
                  onAccessChange={refreshAccess}
                />
              </DefaultPageSizeContext.Provider>
            ) : null}
          </ModuleBoundary>
        </AdminLayout>
      </ModuleBoundary>
    )
    return (
      <ThemeProvider accountID={screen.account.id} area={settings ? "personal" : "console"} settings={siteTheme}>
        {consolePage}
      </ThemeProvider>
    )
  }

  const authPage = (
    <AuthPage
      loginLogo={loginLogo}
      kind={screen.kind}
      busy={busy}
      error={error}
      notice={notice}
      onSubmit={submit}
      onSwitch={(kind) => {
        setError("")
        setNotice("")
        setScreen({ kind })
      }}
      onRetry={() => {
        setError("")
        setScreen({ kind: "loading" })
        setAttempt((value) => value + 1)
      }}
    />
  )
  return (
    <ThemeProvider settings={screen.kind === "loading" ? pendingTheme : siteTheme}>
      {home && ["login", "activate", "register", "recover"].includes(screen.kind) ? (
        <ModuleBoundary><HomeRoute info={siteInfo} /></ModuleBoundary>
      ) : authPage}
    </ThemeProvider>
  )
}

export default App
