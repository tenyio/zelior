import { useEffect, useId, useState, type FormEvent } from "react"

import { StatusBadge } from "@/components/admin-list"
import { RecordDialog, RecordForm } from "@/components/record-dialog"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { ApiError } from "@/lib/api"

export type AssignmentOption = {
  id: string
  title: string
  description?: string | null
  inactive?: boolean
  grantable?: boolean
  assigned: boolean
  depth?: number
}

type Selection = { version: number; options: AssignmentOption[] }
type LoadedSelection = Selection & { selected: Set<string>; ends: number[] }

function selectionEnds(options: AssignmentOption[], cascade: boolean) {
  const ends = options.map((_, index) => index + 1)
  if (!cascade) return ends

  const ancestors: number[] = []
  for (const [index, option] of options.entries()) {
    const depth = option.depth ?? 0
    while (
      ancestors.length &&
      (options[ancestors[ancestors.length - 1]].depth ?? 0) >= depth
    ) {
      ends[ancestors.pop()!] = index
    }
    ancestors.push(index)
  }
  for (const index of ancestors) ends[index] = options.length
  return ends
}

function changeable(option: AssignmentOption) {
  return option.grantable !== false || option.assigned
}

export type AssignmentCallbacks = {
  token: string
  onExpired: (token: string) => void
  onClose: () => void
  onSaved: () => void
}

export function AssignmentDialog({
  token,
  id,
  title,
  description,
  entity,
  cascade = false,
  load,
  replace,
  onExpired,
  onClose,
  onSaved,
}: AssignmentCallbacks & {
  id: string
  title: string
  description: string
  entity: string
  cascade?: boolean
  load: (token: string, id: string, signal: AbortSignal) => Promise<Selection>
  replace: (
    token: string,
    id: string,
    version: number,
    ids: string[]
  ) => Promise<unknown>
}) {
  const checkboxPrefix = useId()
  const [selection, setSelection] = useState<LoadedSelection>()
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState("")
  const [stale, setStale] = useState(false)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    load(token, id, controller.signal)
      .then((data) => {
        if (controller.signal.aborted) return
        setSelection({
          ...data,
          selected: new Set(
            data.options
              .filter((option) => option.assigned)
              .map((option) => option.id)
          ),
          ends: selectionEnds(data.options, cascade),
        })
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else
          setError(
            reason instanceof ApiError ? reason.message : `无法加载${entity}。`
          )
      })
    return () => controller.abort()
  }, [attempt, cascade, entity, id, load, onExpired, token])

  const available = [0]
  const checked = [0]
  for (const [index, option] of (selection?.options ?? []).entries()) {
    available.push(available[index] + Number(changeable(option)))
    checked.push(checked[index] + Number(selection?.selected.has(option.id)))
  }

  function toggle(index: number, value: boolean) {
    setSelection((current) => {
      if (!current) return current
      const selected = new Set(current.selected)
      for (const option of current.options.slice(index, current.ends[index])) {
        if (!changeable(option)) continue
        if (value) selected.add(option.id)
        else selected.delete(option.id)
      }
      return { ...current, selected }
    })
  }

  function reload() {
    setSelection(undefined)
    setError("")
    setStale(false)
    setAttempt((value) => value + 1)
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!selection || saving || stale) return
    const ids = selection.options
      .filter((option) => selection.selected.has(option.id))
      .map((option) => option.id)
    setSaving(true)
    setError("")
    try {
      await replace(token, id, selection.version, ids)
      onSaved()
    } catch (reason) {
      if (reason instanceof ApiError) {
        if (reason.status === 401) onExpired(token)
        else {
          setError(reason.message)
          setStale(
            [
              "VERSION_CONFLICT",
              "ROLE_DISABLED",
              "ROLE_NOT_FOUND",
              "MENU_DISABLED",
              "MENU_NOT_FOUND",
            ].includes(reason.code)
          )
        }
      } else {
        setError(`无法确认保存结果，请刷新${entity}后重试。`)
        setStale(true)
      }
    } finally {
      setSaving(false)
    }
  }

  return (
    <RecordDialog
      title={title}
      description={description}
      busy={saving}
      onClose={onClose}
    >
      <RecordForm
        busy={saving}
        onCancel={onClose}
        onSubmit={save}
        submitDisabled={!selection || stale}
      >
        {selection &&
          (selection.options.length ? (
            <div className="max-h-72 divide-y overflow-y-auto rounded-lg border">
              {selection.options.map((option, index) => {
                const checkboxId = `${checkboxPrefix}-${option.id}`
                const end = selection.ends[index]
                const total = available[end] - available[index]
                const count = checked[end] - checked[index]
                return (
                  <label
                    key={option.id}
                    htmlFor={checkboxId}
                    className="flex cursor-pointer items-center gap-3 px-3 py-2.5 hover:bg-muted/50"
                    style={{
                      paddingInlineStart:
                        12 + 16 * Math.min(option.depth ?? 0, 5),
                    }}
                  >
                    <Checkbox
                      id={checkboxId}
                      disabled={saving || total === 0}
                      checked={
                        count > 0 && (count === total ? true : "indeterminate")
                      }
                      onCheckedChange={(value) => toggle(index, value === true)}
                    />
                    <span className="grid min-w-0 flex-1 gap-0.5 text-sm">
                      <span className="font-medium break-all">
                        {option.title}
                      </span>
                      {option.description && (
                        <span className="text-xs break-all text-muted-foreground">
                          {option.description}
                        </span>
                      )}
                    </span>
                    {option.inactive && <StatusBadge status="DISABLED" />}
                  </label>
                )
              })}
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">
              没有可分配的{entity}。
            </p>
          ))}
        {!selection && !error && (
          <p role="status" className="text-sm text-muted-foreground">
            正在读取{entity}…
          </p>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {error}
          </p>
        )}
        {(stale || (!selection && error)) && (
          <Button
            type="button"
            variant="outline"
            className="justify-self-start"
            onClick={reload}
          >
            刷新{entity}
          </Button>
        )}
      </RecordForm>
    </RecordDialog>
  )
}
