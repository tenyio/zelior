import { Fragment, useState } from "react"
import { CirclePlay, CircleStop, Trash2 } from "lucide-react"
import {
  api,
  ApiError,
  mutationFailure,
  type BatchOperation,
  type BatchResource,
  type BatchRecord,
} from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogTitle,
  AlertDialogDescription,
  AlertDialogHeader,
  AlertDialogFooter,
  AlertDialogCancel,
} from "@/components/ui/alert-dialog"
import {
  DropdownMenu,
  DropdownMenuChevron,
  DropdownMenuContent,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  DropdownMenuItem,
} from "@/components/ui/dropdown-menu"

export type BatchConfig<T> = {
  token: string
  resource: BatchResource
  record: (row: T) => BatchRecord
  status?: boolean
  delete?: boolean
  selectable?: (row: T) => boolean
  onExpired: (token: string) => void
  onAccessChange?: () => void
  setNotice: (message: string) => void
}

const icons = { ENABLED: CirclePlay, DISABLED: CircleStop, DELETE: Trash2 }
const labels = { ENABLED: "启用", DISABLED: "停用", DELETE: "删除" }

function impact(resource: BatchResource, action: BatchOperation) {
  if (resource === "users")
    return action === "DELETE"
      ? "将删除账号及角色关联，已有会话将失效。"
      : "状态发生变化的账号需要重新登录。"
  if (resource === "roles")
    return action === "DELETE"
      ? "将解除用户与这些角色的关联，并清除对应的权限绑定。"
      : "关联用户的权限将立即更新。"
  if (resource === "open-applications" && action !== "ENABLED")
    return action === "DELETE"
      ? "将同时删除客户端和授权记录。"
      : "现有授权将被撤销，重新启用后需要重新授权。"
  if (resource === "dict-types" && action === "DELETE")
    return "只能删除已清空明细的字典。"
  if (resource === "jobs") return "保留各任务的 Cron 表达式。"
  return ""
}

export function BatchActions<T>({
  config,
  rows,
  entity,
  onRefresh,
}: {
  config: BatchConfig<T>
  rows: T[]
  entity: string
  onRefresh: () => void
}) {
  const [pending, setPending] = useState<{
    action: BatchOperation
    records: BatchRecord[]
  }>()
  const [confirmation, setConfirmation] = useState("")
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<ReturnType<typeof mutationFailure>>()
  const records = rows.map(config.record)
  const unit = entity === "用户" ? "名" : entity === "明细" ? "条" : "个"
  const actions: BatchOperation[] = []
  if (config.status) actions.push("ENABLED", "DISABLED")
  if (config.delete) actions.push("DELETE")
  function disabled(action: BatchOperation) {
    if (action === "DELETE") return false
    return records.every(
      (row) => (row.status ?? (row.enabled ? "ENABLED" : "DISABLED")) === action
    )
  }
  function open(action: BatchOperation) {
    setConfirmation("")
    setFailure(undefined)
    setPending({ action, records })
  }
  function close() {
    if (busy) return
    setPending(undefined)
    if (failure?.stale) onRefresh()
  }
  async function submit() {
    if (
      !pending ||
      !actions.includes(pending.action) ||
      disabled(pending.action) ||
      busy ||
      failure?.stale ||
      (pending.action === "DELETE" && confirmation.trim() !== "删除")
    )
      return
    setBusy(true)
    config.setNotice("")
    try {
      const { action, records: targets } = pending
      await api.batch(config.token, config.resource, action, targets)
      setPending(undefined)
      config.setNotice(
        `已${labels[action]} ${targets.length} ${unit}${entity}。`
      )
      onRefresh()
      config.onAccessChange?.()
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) {
        config.onExpired(config.token)
      } else if (
        error instanceof ApiError &&
        error.status === 403 &&
        error.code === "FORBIDDEN"
      ) {
        // Refreshing grants may unmount this dialog. Keep the error on the list.
        config.setNotice(
          `批量${labels[pending.action]}未执行。${error.message}`
        )
        setPending(undefined)
        onRefresh()
      } else setFailure(mutationFailure(error))
    } finally {
      setBusy(false)
    }
  }
  const deleting = pending?.action === "DELETE"
  const revoked = pending && !actions.includes(pending.action)
  return (
    <>
      <div className="hidden items-center gap-1 md:flex">
        {actions.map((action) => {
          const Icon = icons[action]
          return (
            <Button
              key={action}
              variant="ghost"
              aria-label={"批量" + labels[action]}
              className={
                action === "DELETE"
                  ? "rounded-full text-destructive hover:bg-destructive/10 hover:text-destructive"
                  : "rounded-full hover:bg-foreground/10"
              }
              disabled={disabled(action)}
              onClick={() => open(action)}
            >
              <Icon />
              {labels[action]}
            </Button>
          )
        })}
      </div>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            size="sm"
            variant="ghost"
            className="rounded-full px-1.5 md:hidden"
          >
            批量操作
            <DropdownMenuChevron />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {actions.map((action) => {
            const Icon = icons[action]
            return (
              <Fragment key={action}>
                {action === "DELETE" && config.status && (
                  <DropdownMenuSeparator />
                )}
                <DropdownMenuItem
                  variant={action === "DELETE" ? "destructive" : "default"}
                  disabled={disabled(action)}
                  onSelect={() => open(action)}
                >
                  <Icon />
                  批量{labels[action]}
                </DropdownMenuItem>
              </Fragment>
            )
          })}
        </DropdownMenuContent>
      </DropdownMenu>
      {pending && (
        <AlertDialog
          open
          onOpenChange={(open) => {
            if (!open) close()
          }}
        >
          <AlertDialogContent className="max-h-[90dvh] overflow-y-auto overscroll-contain">
            <AlertDialogHeader>
              <AlertDialogTitle>
                批量{labels[pending.action]} {pending.records.length} {unit}
                {entity}
              </AlertDialogTitle>
              <AlertDialogDescription>
                {impact(config.resource, pending.action)}
                {deleting ? "此操作无法撤销。" : "确认继续吗？"}
              </AlertDialogDescription>
            </AlertDialogHeader>
            {deleting && (
              <label className="grid gap-2 text-sm">
                输入「删除」以确认
                <Input
                  autoComplete="off"
                  disabled={busy}
                  value={confirmation}
                  onChange={(e) => setConfirmation(e.target.value)}
                />
              </label>
            )}
            {(revoked || failure) && (
              <p role="alert" className="text-sm text-destructive">
                {revoked
                  ? "操作权限已变更，请取消后重新选择。"
                  : failure?.message}
              </p>
            )}
            <AlertDialogFooter>
              <AlertDialogCancel disabled={busy}>
                {failure?.stale ? "关闭并刷新" : "取消"}
              </AlertDialogCancel>
              <Button
                variant={deleting ? "destructive" : "default"}
                disabled={
                  busy ||
                  revoked ||
                  failure?.stale ||
                  (deleting && confirmation.trim() !== "删除")
                }
                onClick={submit}
              >
                {busy ? "正在处理…" : "确认" + labels[pending.action]}
              </Button>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </>
  )
}
