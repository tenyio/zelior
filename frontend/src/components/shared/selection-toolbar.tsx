import { useEffect, useEffectEvent, type ReactNode, type Ref } from "react"
import { createPortal } from "react-dom"
import { X } from "lucide-react"
import { Button } from "@/components/ui/button"

export function SelectionToolbar({
  ref,
  count,
  onClear,
  busy = false,
  children,
}: {
  ref?: Ref<HTMLDivElement>
  count: number
  onClear: () => void
  busy?: boolean
  children: ReactNode
}) {
  const clear = useEffectEvent(onClear)
  useEffect(() => {
    if (busy) return
    function clearOnEscape(event: KeyboardEvent) {
      if (
        event.key !== "Escape" ||
        event.defaultPrevented ||
        document.querySelector(
          '[role="dialog"], [role="alertdialog"], [role="menu"], [role="listbox"]'
        )
      )
        return
      clear()
    }
    document.addEventListener("keydown", clearOnEscape)
    return () => document.removeEventListener("keydown", clearOnEscape)
  }, [busy])
  return createPortal(
    <div
      ref={ref}
      role="toolbar"
      aria-label="批量操作"
      className="fixed bottom-[max(1rem,env(safe-area-inset-bottom))] left-1/2 z-40 flex w-max max-w-[calc(100vw-1rem)] -translate-x-1/2 items-center gap-0.5 rounded-full border bg-popover py-1.5 pr-1.5 pl-2.5 text-sm whitespace-nowrap text-popover-foreground shadow-[0_5px_18px_rgba(0,0,0,0.14),0_1px_3px_rgba(0,0,0,0.06)] max-sm:gap-0 md:gap-1 md:pl-3 [&>button]:rounded-full max-sm:[&>button]:px-2"
    >
      <span role="status" className="flex items-center gap-1.5">
        <strong className="min-w-6 rounded-full bg-muted px-1.5 py-0.5 text-center text-xs tabular-nums">
          {count}
        </strong>
        <span className="text-xs sm:text-sm">项已选</span>
      </span>
      <Button
        type="button"
        variant="ghost"
        className="hidden rounded-full text-muted-foreground sm:inline-flex"
        onClick={onClear}
      >
        取消全选
      </Button>
      <span aria-hidden="true" className="mx-1 h-4 w-px bg-border" />

      {children}
      <span
        aria-hidden="true"
        className="mx-1 hidden h-4 w-px bg-border sm:block"
      />
      <Button
        type="button"
        variant="ghost"
        className="rounded-full px-1.5 text-muted-foreground sm:px-2"
        aria-label="取消选择"
        title="取消选择 (Esc)"
        onClick={onClear}
      >
        <kbd className="hidden rounded border bg-muted/50 px-1.5 font-mono text-xs sm:inline">
          Esc
        </kbd>
        <X className="size-3.5" />
      </Button>
    </div>,
    document.body
  )
}
