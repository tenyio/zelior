import { useEffect, useState } from "react"
import { guardPageLeave } from "@/lib/page-location"
import { CircleAlert, X } from "lucide-react"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"

export function UnsavedChanges({
  saving = false,
  settings = false,
}: {
  saving?: boolean
  settings?: boolean
}) {
  return useUnsavedChanges(true, saving, settings).prompt
}

export function useUnsavedChanges(
  dirty: boolean,
  saving = false,
  settings = false
) {
  const [leave, setLeave] = useState<() => void>()
  useEffect(() => {
    if (!dirty) return
    const release = guardPageLeave((proceed) => {
      if (!saving) setLeave(() => proceed)
    })
    function unload(event: BeforeUnloadEvent) {
      event.preventDefault()
      event.returnValue = true
    }
    window.addEventListener("beforeunload", unload)
    return () => {
      release()
      window.removeEventListener("beforeunload", unload)
    }
  }, [dirty, saving])

  function confirmLeave(proceed: () => void) {
    if (saving) return
    if (dirty) setLeave(() => proceed)
    else proceed()
  }

  const prompt = (
    <AlertDialog
      open={!!leave}
      onOpenChange={(open) => {
        if (!open) setLeave(undefined)
      }}
    >
      <AlertDialogContent
        overlayClassName="bg-black/45 supports-backdrop-filter:backdrop-blur-none"
        className="gap-4 rounded-lg shadow-xl data-[size=default]:sm:max-w-[28rem]"
      >
        <AlertDialogHeader className="place-items-start gap-2 text-left">
          <AlertDialogTitle className="flex items-center gap-3 pr-8 font-semibold">
            <CircleAlert className="size-5 text-amber-600" />
            存在未保存的{settings ? "配置" : "修改"}
          </AlertDialogTitle>
          <AlertDialogDescription className="text-foreground/80">
            当前页面存在未保存的{settings ? "配置" : "修改"}
            ，离开后更改将丢失。是否确认离开？
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter className="flex-row justify-start gap-3 bg-background py-3 sm:justify-start">
          <AlertDialogAction
            className="bg-red-600 text-white hover:bg-red-700"
            onClick={leave}
          >
            确认离开
          </AlertDialogAction>
          <AlertDialogCancel>取消</AlertDialogCancel>
        </AlertDialogFooter>
        <button
          type="button"
          aria-label="关闭弹窗"
          className="absolute top-3 right-3 rounded-md p-1.5 text-muted-foreground hover:bg-muted"
          onClick={() => setLeave(undefined)}
        >
          <X className="size-4" />
        </button>
      </AlertDialogContent>
    </AlertDialog>
  )
  return { confirmLeave, prompt }
}
