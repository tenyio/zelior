import { useState } from "react"
import { CloudUpload, Link2, X } from "lucide-react"
import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { ApiError, request } from "@/lib/http"
import { Choose, Field } from "./controls"
import { fileSize, maxBytes, downloadFile, type Library } from "./files"

export function UploadDialog({
  library,
  token,
  group,
  policy,
  close,
  busy,
  error,
  run,
  done,
  onImage,
}: {
  onImage?: (path: string) => void
  library: Library
  token: string
  group: string
  policy: string
  close: () => void
  busy: boolean
  error: string
  run: (action: () => Promise<void>) => Promise<void>
  done: (policy: string, group: string) => void
}) {
  const [files, setFiles] = useState<File[]>([])
  const [links, setLinks] = useState("")
  const [remote, setRemote] = useState(false)
  const [progress, setProgress] = useState("")
  const urls = links
    .split(/\r?\n/)
    .map((s) => s.trim())
    .filter(Boolean)
  const visible = library.policies
    .filter((p) => !p.options.hidden)
    .sort((a, b) => b.options.priority - a.options.priority)
  const available = visible.filter((p) => p.configured)
  const initial = available.find((p) => p.id === policy) ?? available[0]
  const [choice, setChoice] = useState(initial?.id)
  const selected = available.find((p) => p.id === choice) ?? initial
  function add(newFiles: FileList | null) {
    if (newFiles?.length) setFiles((list) => [...list, ...Array.from(newFiles)])
  }
  async function upload(policyID: string, groupID: string) {
    const query = new URLSearchParams({ policy_id: policyID })
    if (groupID) query.set("group_id", groupID)
    const queue = remote ? urls : files
    if (onImage && queue.length !== 1)
      throw new ApiError(400, "IMAGE", "请一次选择一张图片。")
    for (const [index, source] of queue.entries()) {
      setProgress("正在上传 " + (index + 1) + " / " + queue.length)
      try {
        const file =
          typeof source === "string"
            ? await downloadFile(source).catch(() => {
                throw new ApiError(
                  400,
                  "IMPORT",
                  "无法读取链接，请确认文件不超过 128 MB 且来源允许跨域下载。"
                )
              })
            : source
        if (!file.size || file.size > maxBytes)
          throw new ApiError(
            400,
            "SIZE",
            "文件为空或超过系统单文件上限 128 MB。"
          )
        if (onImage && !file.type.startsWith("image/"))
          throw new ApiError(400, "IMAGE", "请选择图片文件。")
        const form = new FormData()
        form.set("file", file)
        const result = await request<{
          data: { public_path: string; media_type: string }
        }>("/attachments?" + query, {
          method: "POST",
          body: form,
          token,
        })
        if (onImage) {
          if (!result.data.media_type.startsWith("image/"))
            throw new ApiError(400, "IMAGE", "附件已上传，但无法识别为图片。")
          onImage(result.data.public_path)
          return
        }
        if (remote) setLinks(urls.slice(index + 1).join("\n"))
        else setFiles(files.slice(index + 1))
      } catch (err) {
        setProgress("已上传 " + index + " 个，剩余文件已保留。")
        throw err
      }
    }
    done(policyID, groupID)
  }
  return (
    <RecordDialog
      title="上传附件"
      busy={busy}
      onClose={close}
      description="上传后任何人均可通过链接访问。"
    >
      <RecordForm
        busy={busy}
        error={error}
        dirty={!!files.length || !!links.trim()}
        onCancel={close}
        submitDisabled={!initial || !(remote ? urls.length : files.length)}
        submitLabel="上传"
        onSubmit={(e) => {
          e.preventDefault()
          const form = new FormData(e.currentTarget)
          void run(() =>
            upload(String(form.get("policy")), String(form.get("group")))
          )
        }}
      >
        <div className="grid grid-cols-2 gap-3">
          <Field label="存储策略">
            <Choose
              name="policy"
              required
              value={selected?.id ?? ""}
              onChange={(e) => setChoice(e.target.value)}
            >
              {visible.map((p) => (
                <option
                  key={p.id}
                  value={p.id}
                  disabled={!available.includes(p)}
                >
                  {p.name}
                  {!available.includes(p) ? "（未配置）" : ""}
                </option>
              ))}
            </Choose>
          </Field>
          <Field label="分组">
            <Choose name="group" defaultValue={group}>
              <option value="">未分组</option>
              {library.groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
            </Choose>
          </Field>
        </div>
        {selected && (
          <p className="text-xs text-muted-foreground">
            系统单文件上限 {fileSize(maxBytes)}
          </p>
        )}
        {!initial && (
          <p className="text-sm text-destructive">
            暂无可用的存储策略，请联系管理员配置。
          </p>
        )}
        <div className="flex gap-1 rounded-lg bg-muted p-1">
          {[false, true].map((value) => (
            <Button
              type="button"
              key={String(value)}
              disabled={value !== remote && (!!files.length || !!links.trim())}
              aria-pressed={remote === value}
              variant="ghost"
              className="flex-1 px-1 text-xs aria-pressed:bg-background aria-pressed:shadow-sm sm:text-sm"
              onClick={() => setRemote(value)}
            >
              {value ? (
                <>
                  <Link2 />
                  通过链接下载
                </>
              ) : (
                <>
                  <CloudUpload />
                  本地上传
                </>
              )}
            </Button>
          ))}
        </div>
        {remote ? (
          <Field label="文件链接">
            <textarea
              className="min-h-36 w-full rounded-lg border bg-background p-3 font-normal"
              value={links}
              onChange={(e) => setLinks(e.target.value)}
              placeholder="每行输入一个 http 或 https 链接"
            />
            <span className="text-xs font-normal text-muted-foreground">
              浏览器下载后再上传。来源需允许跨域读取。
            </span>
          </Field>
        ) : (
          <div
            onPaste={(e) => {
              if (!busy) add(e.clipboardData.files)
            }}
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault()
              if (!busy) add(e.dataTransfer.files)
            }}
          >
            <label className="flex cursor-pointer flex-col items-center gap-2 rounded-xl border border-dashed px-3 py-8 text-center text-sm focus-within:ring-2 hover:bg-muted/40">
              <CloudUpload className="size-8 text-muted-foreground" />
              点击选择或拖入文件
              <span className="text-xs text-muted-foreground">
                {onImage
                  ? "选择一张图片，也可在此粘贴"
                  : "支持多选，也可在此粘贴文件"}
              </span>
              <input
                className="sr-only"
                type="file"
                accept={onImage ? "image/*" : undefined}
                multiple={!onImage}
                onChange={(e) => {
                  add(e.target.files)
                  e.target.value = ""
                }}
              />
            </label>
            {files.map((file, i) => (
              <div
                key={i}
                className="flex items-center gap-2 border-b py-2 text-sm"
              >
                <span className="min-w-0 flex-1 truncate">{file.name}</span>
                <span className="text-xs text-muted-foreground">
                  {fileSize(file.size)}
                </span>
                <Button
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  aria-label={"移除 " + file.name}
                  onClick={() => setFiles(files.filter((_, j) => i !== j))}
                >
                  <X />
                </Button>
              </div>
            ))}
          </div>
        )}
        {progress && (
          <p role="status" className="text-sm">
            {progress}
          </p>
        )}
      </RecordForm>
    </RecordDialog>
  )
}
