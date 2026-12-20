import { useUnsavedChanges } from "@/components/shared/unsaved-changes"
import { useRef, useState } from "react"
import { Copy, Download, Upload } from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@/components/ui/dialog"
import { Textarea } from "@/components/ui/textarea"
import { newID, importPalette, type Palette } from "@/lib/themes"

type Props = {
  palette?: Palette
  onImport: (palette: Palette) => void
  onClose: () => void
}

export function ThemeTransfer({ palette, onImport, onClose }: Props) {
  const [raw, setRaw] = useState(
    palette ? JSON.stringify(palette, null, 2) : ""
  )
  const [message, setMessage] = useState("")
  const text = useRef<HTMLTextAreaElement>(null)

  async function readFile(input: File) {
    try {
      if (input.size > 16384) throw new Error()
      setRaw(await input.text())
      setMessage("")
    } catch {
      setRaw("")
      setMessage("无法读取文件，请选择不超过 16 KB 的 JSON 文件。")
    }
  }

  function submit() {
    try {
      onImport(importPalette(raw, newID()))
    } catch {
      setMessage("主题格式无效，请使用 Zelior 导出的主题 JSON。")
    }
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(raw)
      setMessage("已复制主题 JSON。")
    } catch {
      text.current?.select()
      setMessage("已选中主题 JSON，请手动复制。")
    }
  }

  function download() {
    if (!palette) return
    const link = document.createElement("a")
    link.href = URL.createObjectURL(
      new Blob([raw], { type: "application/json" })
    )
    link.download = palette.id + ".json"
    link.click()
    window.setTimeout(() => URL.revokeObjectURL(link.href), 30000)
  }

  const { prompt, confirmLeave } = useUnsavedChanges(!palette && !!raw)
  return (
    <>
      {prompt}
      <Dialog
        open
        onOpenChange={(open) => {
          if (!open) confirmLeave(onClose)
        }}
      >
        <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>{palette ? "导出主题" : "导入主题"}</DialogTitle>
            <DialogDescription>
              {palette
                ? "下载 JSON 文件或复制下方内容。"
                : "选择 Zelior 主题文件或粘贴 JSON，确认预览后保存。"}
            </DialogDescription>
          </DialogHeader>
          {!palette && (
            <input
              type="file"
              aria-label="选择主题文件"
              accept=".json,application/json"
              className="w-full min-w-0 text-xs file:mr-3 file:cursor-pointer file:rounded-md file:border file:bg-muted file:px-3 file:py-2"
              onChange={(event) => {
                const input = event.target.files?.[0]
                if (input) void readFile(input)
              }}
            />
          )}
          <Textarea
            aria-label="主题 JSON"
            readOnly={!!palette}
            value={raw}
            maxLength={16384}
            spellCheck={false}
            className="max-h-[38dvh] min-h-36 font-mono text-xs md:text-xs"
            onChange={(event) => {
              setRaw(event.target.value)
              setMessage("")
            }}
          />
          {message && (
            <p role="status" className="text-xs text-muted-foreground">
              {message}
            </p>
          )}
          <DialogFooter>
            {palette ? (
              <>
                <Button variant="outline" onClick={copy}>
                  <Copy />
                  复制 JSON
                </Button>
                <Button onClick={download}>
                  <Download />
                  下载文件
                </Button>
              </>
            ) : (
              <>
                <Button variant="outline" onClick={() => confirmLeave(onClose)}>
                  取消
                </Button>
                <Button disabled={!raw.trim()} onClick={submit}>
                  <Upload />
                  预览主题
                </Button>
              </>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}
