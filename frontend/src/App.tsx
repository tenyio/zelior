import { useCallback, useEffect, useState, type FormEvent } from "react"
import {
  ClipboardList,
  LayoutDashboard,
  ListTree,
  LogIn,
  Monitor,
  Network,
  Shield,
  UsersRound,
} from "lucide-react"

import { Button } from "@/components/ui/button"
import { AdminLayout } from "@/components/admin-layout"
import { EmbeddedMenuPage } from "@/components/embedded-menu-page"
import { menuNavigation } from "@/lib/menu-navigation"
import { navigateToPage, usePageLocation } from "@/lib/page-location"
import { RecordDialog, RecordForm } from "@/components/record-dialog"
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Users } from "@/components/users"
import { Roles } from "@/components/roles"
import { Menus } from "@/components/menus"
import { OperationLogs } from "@/components/operation-logs"
import { LoginLogs } from "@/components/login-logs"
import { ServiceMonitor } from "@/components/service-monitor"
import { Workspace } from "@/components/workspace"
import {
  api,
  ApiError,
  clearCredentials,
  getToken,
  saveCredentials,
  type Account,
  type MenuAccess,
} from "@/lib/api"

type Screen =
  | { kind: "loading" | "setup" | "login" | "unavailable" }
  | { kind: "account"; account: Account; token: string }

const inputClass =
  "h-10 w-full rounded-lg border border-input bg-background px-3 text-sm focus-visible:outline-2 focus-visible:outline-ring"

const adminNavigation = [
  {
    href: "/users",
    icon: UsersRound,
    permission: "system:user:list",
    Page: Users,
  },
  {
    href: "/roles",
    icon: Shield,
    permission: "system:role:list",
    Page: Roles,
  },
  {
    href: "/menus",
    icon: ListTree,
    permission: "system:menu:list",
    Page: Menus,
  },
  {
    href: "/operation-logs",
    icon: ClipboardList,
    permission: "system:operation-log:list",
    Page: OperationLogs,
  },
  {
    href: "/login-logs",
    icon: LogIn,
    permission: "system:login-log:list",
    Page: LoginLogs,
  },
  {
    href: "/monitor",
    icon: Monitor,
    permission: "system:monitor:read",
    Page: ServiceMonitor,
  },
]

const workspaceNavigation = {
  id: "workspace",
  href: "/workspace",
  label: "工作台",
  icon: LayoutDashboard,
}

function message(error: unknown) {
  return error instanceof ApiError
    ? error.message
    : "无法连接后端，请确认 Go 服务已启动。"
}

function Field({
  label,
  name,
  password,
  autocomplete,
  minLength,
  maxLength,
}: {
  label: string
  name: string
  password?: boolean
  autocomplete?: string
  minLength?: number
  maxLength: number
}) {
  return (
    <label className="grid gap-2 text-sm font-medium">
      {label}
      <input
        className={inputClass}
        name={name}
        type={password ? "password" : "text"}
        autoComplete={autocomplete}
        required
        minLength={minLength}
        maxLength={maxLength}
      />
    </label>
  )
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
  const can = (permission: string) =>
    access?.is_super_admin === true ||
    access?.permissions.includes(permission) === true
  const { nodes, pages, frames } = menuNavigation(
    access?.menus ?? [],
    adminNavigation,
    can
  )
  const activePage = pages.find((page) => page.href === requestedHref)
  const activeFrame = frames.find((frame) => frame.href === requestedHref)
  const activeHref =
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
      <AdminLayout
        navigation={nodes}
        workspace={access ? workspaceNavigation : undefined}
        account={screen.account}
        busy={busy}
        activeHref={activeHref}
        onPassword={() => changeAccountAction("password")}
        onLogout={() => changeAccountAction("logout")}
      >
        {!accountAction && error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        {accountAction === "password" && (
          <RecordDialog
            title="修改密码"
            description="保存后需使用新密码重新登录。"
            busy={busy}
            onClose={() => changeAccountAction()}
          >
            <RecordForm
              busy={busy}
              onCancel={() => changeAccountAction()}
              onSubmit={submit}
            >
              <Field
                name="current_password"
                label="当前密码"
                password
                autocomplete="current-password"
                maxLength={128}
              />
              <Field
                name="new_password"
                label="新密码"
                password
                autocomplete="new-password"
                minLength={10}
                maxLength={128}
              />
              {error && (
                <p role="alert" className="text-sm text-destructive">
                  {error}
                </p>
              )}
            </RecordForm>
          </RecordDialog>
        )}
        {accountAction === "logout" && (
          <AlertDialog
            open
            onOpenChange={(open) => {
              if (!open && !busy) changeAccountAction()
            }}
          >
            <AlertDialogContent>
              <AlertDialogHeader>
                <AlertDialogTitle>退出登录</AlertDialogTitle>
                <AlertDialogDescription>
                  退出当前账号的登录会话。
                </AlertDialogDescription>
              </AlertDialogHeader>
              {error && (
                <p role="alert" className="text-sm text-destructive">
                  {error}
                </p>
              )}
              <AlertDialogFooter>
                <AlertDialogCancel disabled={busy}>取消</AlertDialogCancel>
                <Button
                  variant="destructive"
                  disabled={busy}
                  onClick={() => void logout(screen.token)}
                >
                  {busy ? "正在退出…" : "退出登录"}
                </Button>
              </AlertDialogFooter>
            </AlertDialogContent>
          </AlertDialog>
        )}
        {activeHref === workspaceNavigation.href ? (
          <Workspace
            account={screen.account}
            token={screen.token}
            modules={pages}
            onExpired={sessionExpired}
          />
        ) : Page ? (
          <Page
            token={screen.token}
            onExpired={sessionExpired}
            can={can}
            isSuperAdmin={access?.is_super_admin === true}
            onAccessChange={refreshMenus}
          />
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
      </AdminLayout>
    )
  }

  const setup = screen.kind === "setup"
  return (
    <main className="grid min-h-svh place-items-center bg-muted/40 px-5 py-8">
      <section
        aria-labelledby="title"
        className="w-full max-w-md rounded-2xl border bg-card p-7 shadow-sm sm:p-9"
      >
        <div className="mb-5 flex items-center gap-2 text-sm font-semibold">
          <Network className="size-5" aria-hidden="true" />
          Zelior
        </div>
        <h1 id="title" className="mb-5 text-2xl font-semibold">
          {setup ? "初始化系统" : "管理后台"}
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
        {screen.kind === "loading" && (
          <p role="status" className="text-sm text-muted-foreground">
            正在连接后端…
          </p>
        )}
        {screen.kind === "unavailable" && (
          <Button
            onClick={() => {
              setError("")
              setScreen({ kind: "loading" })
              setAttempt((value) => value + 1)
            }}
          >
            重试
          </Button>
        )}
        {(setup || screen.kind === "login") && (
          <form key={screen.kind} onSubmit={submit} className="grid gap-4">
            <Field
              name="username"
              label={setup ? "超级管理员账号" : "账号"}
              autocomplete="username"
              maxLength={64}
            />
            {setup && (
              <Field name="display_name" label="显示名称" maxLength={100} />
            )}
            <Field
              name="password"
              label="密码"
              password
              autocomplete={setup ? "new-password" : "current-password"}
              minLength={setup ? 10 : undefined}
              maxLength={128}
            />
            <Button className="mt-2 w-full" disabled={busy}>
              {setup ? "创建超级管理员" : "登录"}
            </Button>
          </form>
        )}
      </section>
    </main>
  )
}

export default App
