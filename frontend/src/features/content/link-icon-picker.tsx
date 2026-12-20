import { useState, type ReactNode } from "react"
import { Images, X } from "lucide-react"
import { LinkIcon } from "@/components/shared/link-icon"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog"
import { IconGrid } from "@/features/content/icon-library"

export function LinkIconPicker({
  value,
  label,
  onChange,
  imageUnavailable,
  faviconFor,
  renderImage,
}: {
  value: string
  label: string
  onChange: (icon: string) => void
  imageUnavailable: string
  faviconFor?: string
  renderImage?: (select: (icon: string) => void, close: () => void) => ReactNode
}) {
  const [open, setOpen] = useState(false)
  const [upload, setUpload] = useState(false)
  function select(next: string) {
    onChange(next)
    setUpload(false)
    setOpen(false)
  }
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button
          type="button"
          size="icon"
          variant="outline"
          title="选择或上传图标"
          aria-label={label}
        >
          <LinkIcon icon={value} faviconFor={faviconFor} />
        </Button>
      </DialogTrigger>
      <DialogContent
        aria-describedby={undefined}
        className="grid h-[min(42rem,90dvh)] grid-cols-1 grid-rows-[auto_auto_minmax(0,1fr)] sm:max-w-xl"
      >
        <DialogTitle>选择图标</DialogTitle>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            size="sm"
            variant="outline"
            type="button"
            disabled={!value}
            onClick={() => select("")}
          >
            <X />
            清除图标
          </Button>
          <Button
            size="sm"
            type="button"
            onClick={() => setUpload(true)}
            disabled={!renderImage}
          >
            <Images />
            选择图片
          </Button>
          {!renderImage && (
            <p className="text-xs text-muted-foreground">{imageUnavailable}</p>
          )}
        </div>
        <IconGrid selected={value} picker onPick={select} />
        {upload && renderImage?.(select, () => setUpload(false))}
      </DialogContent>
    </Dialog>
  )
}
