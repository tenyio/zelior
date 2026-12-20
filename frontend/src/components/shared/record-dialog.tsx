import {
  createContext,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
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
import { cn } from "@/lib/utils"

import { useUnsavedChanges } from "./unsaved-changes"

const RecordChanges = createContext<{
  setDirty: (dirty: boolean) => void
  confirmLeave: (proceed: () => void) => void
} | null>(null)

// Include unnamed controls such as the menu type, but never retain passwords.
function formValues(form: HTMLFormElement) {
  const values = []
  for (const field of Array.from(form.elements)) {
    if (field instanceof HTMLInputElement) {
      if (field.readOnly || field.type === "hidden") continue
      if (field.type === "checkbox" || field.type === "radio")
        values.push(field.checked)
      else if (field.type === "password") values.push(Boolean(field.value))
      else values.push(field.value)
    } else if (
      field instanceof HTMLSelectElement ||
      field instanceof HTMLTextAreaElement
    ) {
      values.push(field.value)
    }
  }
  return JSON.stringify(values)
}

export function RecordDialog({
  title,
  className,
  description,
  busy,
  onClose,
  children,
}: {
  title: string
  className?: string
  description?: string
  busy?: boolean
  onClose: () => void
  children: ReactNode
}) {
  const [dirty, setDirty] = useState(false)
  const { confirmLeave, prompt } = useUnsavedChanges(dirty, busy)
  return (
    <RecordChanges.Provider value={{ setDirty, confirmLeave }}>
      <Dialog
        open
        onOpenChange={(open) => {
          if (!open && !busy) confirmLeave(onClose)
        }}
      >
        <DialogContent
          className={cn(
            "max-h-[85dvh] grid-cols-1 overflow-y-auto overscroll-contain wrap-anywhere has-[form]:flex has-[form]:flex-col has-[form]:overflow-hidden sm:max-w-lg",
            className
          )}
          showCloseButton={!busy}
          {...(!description && { "aria-describedby": undefined })}
        >
          <DialogHeader className="pr-7">
            <DialogTitle>{title}</DialogTitle>
            {description && (
              <DialogDescription>{description}</DialogDescription>
            )}
          </DialogHeader>
          {children}
        </DialogContent>
      </Dialog>
      {prompt}
    </RecordChanges.Provider>
  )
}

export function RecordForm({
  children,
  busy,
  error,
  dirty,
  extraDirty = false,
  submitLabel = "保存",
  submitDisabled,
  onCancel,
  onSubmit,
}: {
  children: ReactNode
  busy: boolean
  error?: string
  dirty?: boolean
  extraDirty?: boolean
  submitLabel?: string
  submitDisabled?: boolean
  onCancel: () => void
  onSubmit: FormEventHandler<HTMLFormElement>
}) {
  const changes = useContext(RecordChanges)
  const form = useRef<HTMLFormElement>(null)
  const initial = useRef<string | undefined>(undefined)
  function updateDirty() {
    if (!form.current || !changes) return
    if (dirty !== undefined) {
      changes.setDirty(dirty)
      return
    }
    const current = formValues(form.current)
    initial.current ??= current
    changes.setDirty(extraDirty || current !== initial.current)
  }
  // A dialog may replace a submitted form with a read-only result.
  const setDirty = changes?.setDirty
  useLayoutEffect(() => () => setDirty?.(false), [setDirty])
  useLayoutEffect(updateDirty)

  return (
    <form
      ref={form}
      onChange={updateDirty}
      onSubmit={onSubmit}
      className="flex min-h-0 flex-col gap-4"
    >
      <div className="relative -mx-1 min-h-0 [scrollbar-width:thin] overflow-y-auto overscroll-contain px-1 py-1">
        <fieldset disabled={busy} className="grid min-w-0 gap-4">
          {children}
        </fieldset>
      </div>
      {error && (
        <p
          role="alert"
          className="max-h-[20dvh] shrink-0 overflow-y-auto text-sm text-destructive"
        >
          {error}
        </p>
      )}
      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          onClick={() =>
            changes ? changes.confirmLeave(onCancel) : onCancel()
          }
          disabled={busy}
        >
          取消
        </Button>
        <Button type="submit" disabled={busy || submitDisabled}>
          {busy ? "正在保存…" : submitLabel}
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
            <Input
              value={confirmation}
              autoComplete="off"
              disabled={busy}
              onChange={(event) => setConfirmation(event.target.value)}
            />
          </label>
        )}
        {feedback}
        <AlertDialogFooter>
          <AlertDialogCancel disabled={busy}>取消</AlertDialogCancel>
          <Button
            variant="destructive"
            onClick={onConfirm}
            disabled={
              busy ||
              confirmDisabled ||
              (!!confirmationText && confirmation.trim() !== confirmationText)
            }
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
  const [attempt, setAttempt] = useState(0)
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
  }, [token, id, load, onExpired, attempt])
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
          <dl className="divide-y rounded-lg border px-4 text-sm">
            {fields(response.record).map(({ label, value }) => (
              <div
                key={label}
                className="grid grid-cols-[5rem_minmax(0,1fr)] items-baseline gap-3 py-3"
              >
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="wrap-anywhere">{value}</dd>
              </div>
            ))}
          </dl>
        ))}
      <DialogFooter>
        {response && "error" in response && (
          <Button
            onClick={() => {
              setResponse(undefined)
              setAttempt((previous) => previous + 1)
            }}
          >
            重试
          </Button>
        )}
        <Button variant="outline" onClick={onClose}>
          关闭
        </Button>
      </DialogFooter>
    </RecordDialog>
  )
}
