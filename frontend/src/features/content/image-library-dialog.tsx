import { useState } from "react"
import { Upload } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { useContent, type ContentProps } from "@/features/content/use-content"
import type { Library } from "@/features/content/files"
import { UploadDialog } from "@/features/content/upload-dialog"

export function ImageLibraryDialog({
  access,
  select,
  close,
  uploadFirst = false,
}: {
  access: Pick<ContentProps, "token" | "can" | "onExpired">
  select: (url: string) => void
  close: () => void
  uploadFirst?: boolean
}) {
  const [query, setQuery] = useState("")
  const [page, setPage] = useState(1)
  const [upload, setUpload] = useState(uploadFirst)
  const params = new URLSearchParams({
    type: "image",
    page_size: "20",
    page: String(page),
    q: query.trim(),
  })
  const { data, loadError, loading, error, busy, setError, run } =
    useContent<Library>("/attachments?" + params, access)
  const last = Math.max(1, Math.ceil((data?.total ?? 0) / 20))
  const closeUpload = uploadFirst ? close : () => setUpload(false)
  const uploader = upload && data && (
    <UploadDialog
      library={data}
      token={access.token}
      group={data.admin_group ?? ""}
      policy={data.admin_policy ?? ""}
      busy={busy}
      error={error}
      run={run}
      close={closeUpload}
      done={closeUpload}
      onImage={select}
    />
  )
  if (uploadFirst) {
    return (
      uploader || (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open) close()
          }}
        >
          <DialogContent aria-describedby={undefined}>
            <DialogTitle>上传附件</DialogTitle>
            <p className="text-sm">{loadError || "正在加载存储策略…"}</p>
          </DialogContent>
        </Dialog>
      )
    )
  }
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close()
      }}
    >
      <DialogContent
        className="grid h-[min(35rem,86dvh)] grid-cols-1 grid-rows-[auto_auto_minmax(0,1fr)_auto] sm:max-w-xl"
        aria-describedby={undefined}
      >
        <DialogTitle>选择图片附件</DialogTitle>
        <div className="flex gap-2">
          <Input
            type="search"
            placeholder="搜索图片"
            aria-label="搜索图片"
            value={query}
            onChange={(event) => {
              setQuery(event.target.value)
              setPage(1)
            }}
          />
          {access.can("content:attachment:upload") && (
            <Button
              size="sm"
              type="button"
              disabled={!data || busy}
              onClick={() => {
                setError("")
                setUpload(true)
              }}
            >
              <Upload />
              上传
            </Button>
          )}
        </div>
        <div className="min-h-0 overflow-y-auto overscroll-contain text-sm">
          {loadError ||
            (loading ? (
              "正在加载图片…"
            ) : data?.files.length ? (
              <div className="grid grid-cols-[repeat(auto-fill,minmax(5rem,1fr))] gap-2">
                {data.files.map((file) => (
                  <button
                    type="button"
                    className="grid min-w-0 cursor-pointer gap-1 rounded-lg border p-2 hover:bg-muted"
                    key={file.id}
                    onClick={() => select(file.public_path)}
                    title={file.name}
                  >
                    <img
                      src={file.public_path}
                      alt=""
                      className="aspect-square w-full object-contain"
                      loading="lazy"
                    />
                    <span className="truncate text-xs">{file.name}</span>
                  </button>
                ))}
              </div>
            ) : (
              "暂无可选择的图片"
            ))}
        </div>
        <div className="flex items-center justify-end gap-3 text-sm">
          <Button
            size="sm"
            variant="outline"
            disabled={loading || page <= 1}
            onClick={() => setPage(page - 1)}
          >
            上一页
          </Button>
          {page} / {last}
          <Button
            size="sm"
            variant="outline"
            disabled={loading || page >= last}
            onClick={() => setPage(page + 1)}
          >
            下一页
          </Button>
        </div>
        {uploader}
      </DialogContent>
    </Dialog>
  )
}
