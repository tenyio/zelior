import {
  useEffect,
  useState,
  type FormEventHandler,
  type ReactNode,
} from "react"

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { ApiError } from "@/lib/api"

export function RecordDialog({
  title,
  description,
  busy,
  onClose,
  children,
}: {
  title: string
  description?: string
  busy?: boolean
  onClose: () => void
  children: ReactNode
}) {
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) onClose()
      }}
    >
      <DialogContent
        className="max-h-[85svh] overflow-y-auto sm:max-w-lg"
        showCloseButton={!busy}
        {...(!description && { "aria-describedby": undefined })}
      >
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  )
}

export function RecordForm({
  children,
  busy,
  submitDisabled,
  onCancel,
  onSubmit,
}: {
  children: ReactNode
  busy: boolean
  submitDisabled?: boolean
  onCancel: () => void
  onSubmit: FormEventHandler<HTMLFormElement>
}) {
  return (
    <form onSubmit={onSubmit} className="grid gap-4">
      <fieldset disabled={busy} className="grid min-w-0 gap-4">
        {children}
      </fieldset>
      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          onClick={onCancel}
          disabled={busy}
        >
          取消
        </Button>
        <Button type="submit" disabled={busy || submitDisabled}>
          {busy ? "正在保存…" : "保存"}
        </Button>
      </DialogFooter>
    </form>
  )
}

export function DeleteRecordDialog({
  title,
  name,
  description,
  busy,
  confirmDisabled,
  confirmationText,
  feedback,
  onCancel,
  onConfirm,
}: {
  title: string
  name: string
  description?: string
  busy: boolean
  confirmDisabled?: boolean
  confirmationText?: string
  feedback?: ReactNode
  onCancel: () => void
  onConfirm: () => void
}) {
  const [confirmation, setConfirmation] = useState("")
  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) onCancel()
      }}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>
            确认删除「{name}」吗？{description}
          </AlertDialogDescription>
        </AlertDialogHeader>
          {confirmationText && (
            <label className="grid gap-2 text-sm font-medium">
              输入「{confirmationText}」以确认
              <Input value={confirmation} autoComplete="off" disabled={busy} onChange={(event) => setConfirmation(event.target.value)} />
            </label>
          )}
        {feedback}
        <AlertDialogFooter>
          <AlertDialogCancel disabled={busy}>取消</AlertDialogCancel>
          <Button
            variant="destructive"
            onClick={onConfirm}
              disabled={busy || confirmDisabled || (!!confirmationText && confirmation.trim() !== confirmationText)}
          >
            {busy ? "正在删除…" : "确认删除"}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

export function RecordDetails<T>({
  title,
  id,
  token,
  load,
  fields,
  onExpired,
  onClose,
}: {
  title: string
  id: string
  token: string
  load: (token: string, id: string, signal: AbortSignal) => Promise<T>
  fields: (record: T) => { label: string; value: ReactNode }[]
  onExpired: (token: string) => void
  onClose: () => void
}) {
  const [response, setResponse] = useState<{ record: T } | { error: string }>()
  useEffect(() => {
    const controller = new AbortController()
    load(token, id, controller.signal)
      .then((record) => {
        if (!controller.signal.aborted) setResponse({ record })
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return
        if (error instanceof ApiError && error.status === 401) onExpired(token)
        else
          setResponse({
            error: error instanceof ApiError ? error.message : "无法加载详情。",
          })
      })
    return () => controller.abort()
  }, [token, id, load, onExpired])
  return (
    <RecordDialog title={title} onClose={onClose}>
      {!response && (
        <p role="status" className="text-sm text-muted-foreground">
          正在加载详情…
        </p>
      )}
      {response &&
        ("error" in response ? (
          <p role="alert" className="text-sm text-destructive">
            {response.error}
          </p>
        ) : (
          <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-3 text-sm">
            {fields(response.record).map(({ label, value }) => (
              <div key={label} className="contents">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="wrap-anywhere">{value}</dd>
              </div>
            ))}
          </dl>
        ))}
      <DialogFooter>
        <Button variant="outline" onClick={onClose}>
          关闭
        </Button>
      </DialogFooter>
    </RecordDialog>
  )
}
