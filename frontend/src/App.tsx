import { lazy, useCallback, useEffect, useState, type FormEvent } from "react"

import { ModuleBoundary } from "@/components/module-boundary"
import { EmbeddedMenuPage } from "@/components/layout/embedded-menu-page"
import { Button } from "@/components/ui/button"
import { AccountDialogs } from "@/features/auth/account-dialogs"
import { AuthPage } from "@/features/auth/auth-page"
import { settingsSections } from "@/features/settings/settings-navigation"

import { Workspace } from "@/features/workspace/workspace"
import { DefaultPageSizeContext } from "@/hooks/use-default-page-size"
import {
  api,
  ApiError,
  clearCredentials,
  getToken,
  saveCredentials,
  type Account,
  type MenuAccess,
} from "@/lib/api"
import { menuNavigation } from "@/lib/menu-navigation"
import { navigateToPage, usePageLocation } from "@/lib/page-location"
import { adminNavigation, workspaceNavigation } from "@/routes/admin-routes"

const AdminLayout = lazy(() =>
  import("@/components/layout/admin-layout").then((m) => ({ default: m.AdminLayout }))
)
const UserSettings = lazy(() =>
  import("@/features/settings/user-settings").then((m) => ({ default: m.UserSettings }))
)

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
  const [screen, setScreen] = useState<Screen>({ kind: "loading" })
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const [notice, setNotice] = useState("")
  const [attempt, setAttempt] = useState(0)
  const [accountAction, setAccountAction] = useState<"password" | "logout">()
  const [pathname, fragment] = usePageLocation().split("#", 2)
  const legacyHref =
    pathname === "/" && fragment ? `/${fragment.replace(/^\//, "")}` : undefined
  const requestedHref = legacyHref ?? (pathname.replace(/\/$/, "") || "/")
  const [menuRevision, setMenuRevision] = useState(0)
  const [menuResult, setMenuResult] = useState<{
    token: string
    access?: MenuAccess
    error?: string
  }>()
  const token = screen.kind === "account" ? screen.token : undefined
  const menu = token && menuResult?.token === token ? menuResult : undefined
  const access = menu?.access
  const uiSettings = access?.ui_settings
  const can = (permission: string) =>
    access?.is_super_admin === true ||
    (permission !== "open:application:manage" && access?.permissions.includes(permission) === true)
  const { nodes, pages, frames } = menuNavigation(
    access?.menus ?? [],
    adminNavigation,
    can
  )
  const activePage = pages.find((page) => page.href === requestedHref)
  const activeFrame = frames.find((frame) => frame.href === requestedHref)
  const settings = token
    ? settingsSections.find((section) => section.href === requestedHref)
    : undefined
  const activeHref =
    settings?.href ??
    activePage?.href ??
    activeFrame?.href ??
    (access ? workspaceNavigation.href : "")
  const Page = activePage?.Page

  const refreshMenus = useCallback(
    () => setMenuRevision((value) => value + 1),
    []
  )

  useEffect(() => {
    if (activeHref && (activeHref !== pathname || legacyHref)) {
      const search = activeHref === requestedHref ? location.search : ""
      navigateToPage(activeHref + search, true)
    }
  }, [activeHref, pathname, legacyHref, requestedHref])

  useEffect(() => {
    const controller = new AbortController()
    const token = getToken()
    async function bootstrap() {
      try {
        const { initialized } = await api.setupStatus(controller.signal)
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
          setNotice("会话已失效，请重新登录。")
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
    api
      .menuAccess(token, controller.signal)
      .then((access) => {
        if (!controller.signal.aborted) setMenuResult({ token, access })
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          sessionExpired(token)
        else setMenuResult({ token, error: message(reason) })
      })
    return () => controller.abort()
  }, [menuRevision, sessionExpired, token])

  useEffect(() => {
    if (!token) return
    window.addEventListener("focus", refreshMenus)
    return () => window.removeEventListener("focus", refreshMenus)
  }, [refreshMenus, token])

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
        await api.submitEmail(screen.kind, values)
        setScreen({ kind: "login" })
        setNotice(screen.kind === "register" ? "注册成功，请登录。" : "密码已重置，请重新登录。")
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

  if (screen.kind === "account") {
    return (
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
          appName={uiSettings?.app_name ?? "Zelior"}
          navigation={nodes}
          workspace={access ? workspaceNavigation : undefined}
          account={screen.account}
          busy={busy}
          activeHref={activeHref}
          onSettings={() => navigateToPage(settingsSections[0].href)}
          onPassword={() => changeAccountAction("password")}
          onLogout={() => changeAccountAction("logout")}
        >
          {!accountAction && error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          <AccountDialogs
            action={accountAction}
            busy={busy}
            error={error}
            onClose={() => changeAccountAction()}
            onChangePassword={submit}
            onLogout={() => void logout(screen.token)}
          />
          <ModuleBoundary key={activeHref}>
            {settings ? (
              <UserSettings
                section={settings}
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
                account={screen.account}
                token={screen.token}
                modules={pages}
                canReadOperationLog={can("system:operation-log:read")}
                onExpired={sessionExpired}
              />
            ) : Page ? (
              <DefaultPageSizeContext.Provider value={uiSettings?.default_page_size ?? 10}>
                <Page
                  accountID={screen.account.id}
                  token={screen.token}
                  onExpired={sessionExpired}
                  can={can}
                  isSuperAdmin={access?.is_super_admin === true}
                  onAccessChange={refreshMenus}
                />
              </DefaultPageSizeContext.Provider>
            ) : activeFrame ? (
              <EmbeddedMenuPage title={activeFrame.label} url={activeFrame.url} />
            ) : menu?.error ? (
              <div className="grid justify-items-start gap-3">
                <p role="alert" className="text-sm text-destructive">
                  {menu.error}
                </p>
                <Button variant="outline" onClick={refreshMenus}>
                  重试
                </Button>
              </div>
            ) : (
              <p role="status" className="text-sm text-muted-foreground">
                正在读取菜单权限…
              </p>
            )}
          </ModuleBoundary>
        </AdminLayout>
      </ModuleBoundary>
    )
  }

  return (
    <AuthPage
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
}

export default App
