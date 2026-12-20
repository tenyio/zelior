import { Globe, ImagePlus, X } from "lucide-react"
import { NameAvatar } from "@/components/shared/name-avatar"
import { fileSize } from "@/features/content/files"
import { useEffect, useRef, useState, useSyncExternalStore } from "react"
import {
  codeCooldown,
  requestCode,
  smsRecipient,
  subscribeCodeCooldown,
} from "../auth/code-cooldown"
import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import { Input } from "@/components/ui/input"
import { Button } from "@/components/ui/button"
import { request, ApiError } from "@/lib/http"

type PersonalOptions = {
  can_avatar: boolean
  can_upload: boolean
  avatar: string
  sms: boolean
}
export function usePersonalOptions(
  token: string,
  onExpired: (token: string) => void
) {
  const [options, setOptions] = useState<PersonalOptions>()
  const [failure, setFailure] = useState("")
  useEffect(() => {
    const controller = new AbortController()
    request<{ data: PersonalOptions }>("/me/attachment-options", {
      token,
      signal: controller.signal,
    })
      .then(({ data }) => {
        if (!controller.signal.aborted) {
          setOptions(data)
          setFailure("")
        }
      })
      .catch((e: unknown) => {
        if (controller.signal.aborted) return
        if (e instanceof ApiError && e.status === 401) onExpired(token)
        else setFailure("未能获取头像与手机验证设置，请刷新重试。")
      })
    return () => controller.abort()
  }, [token, onExpired])
  return { options, failure }
}
export function AvatarUpload({
  linkIcon = false,
  token,
  name,
  avatar,
  close,
  onAvatar,
  onExpired,
}: {
  token: string
  name: string
  linkIcon?: boolean
  avatar?: string
  close: () => void
  onAvatar: (url: string) => void
  onExpired: (token: string) => void
}) {
  const input = useRef<HTMLInputElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const selection = useRef(0)
  const [busy, setBusy] = useState(false)
  const [checking, setChecking] = useState(false)
  const [dragging, setDragging] = useState(false)
  const [error, setError] = useState("")
  const [file, setFile] = useState<File>()
  const prompt = file ? "重新选择" : "选择图片"
  function clear() {
    selection.current++
    setChecking(false)
    setFile(undefined)
    setError("")
  }
  async function choose(files: FileList | null) {
    if (busy || !files?.length) return
    const image = files[0]
    clear()
    if (files.length !== 1) return setError("请一次选择一张图片。")
    if (!["image/jpeg", "image/png", "image/gif"].includes(image.type))
      return setError("请选择 PNG、JPEG 或 GIF 图片。")
    if (!image.size || image.size > 5 * 1024 * 1024)
      return setError("请选择非空且不超过 5 MB 的图片。")
    const current = selection.current
    setChecking(true)
    try {
      const bitmap = await createImageBitmap(image)
      try {
        if (current !== selection.current || !canvas.current) return
        const { width, height } = bitmap
        if (width > 4096 || height > 4096)
          return setError("图片宽高不能超过 4096 像素。")
        const context = canvas.current.getContext("2d")
        if (!context) throw new Error()
        const side = Math.min(width, height)
        const size = canvas.current.width
        context.clearRect(0, 0, size, size)
        context.drawImage(
          bitmap,
          (width - side) / 2,
          (height - side) / 2,
          side,
          side,
          0,
          0,
          size,
          size
        )
        setFile(image)
      } finally {
        bitmap.close()
      }
    } catch {
      if (current === selection.current) setError("无法读取图片，请重新选择。")
    } finally {
      if (current === selection.current) setChecking(false)
    }
  }
  async function upload() {
    if (!file || busy || checking) return
    const body = new FormData()
    body.append("file", file)
    setBusy(true)
    setError("")
    try {
      const result = await request<{ data: { public_path: string } }>(
        "/me/attachments?purpose=" + (linkIcon ? "link-icon" : "avatar"),
        { token, method: "POST", body }
      )
      onAvatar(result.data.public_path)
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onExpired(token)
      else
        setError(e instanceof ApiError ? e.message : "上传失败，请稍后再试。")
    } finally {
      setBusy(false)
    }
  }
  return (
    <RecordDialog
      title={linkIcon ? "上传链接图标" : "更换头像"}
      onClose={close}
      busy={busy}
      className="sm:max-w-md"
    >
      <RecordForm
        busy={busy}
        onCancel={close}
        submitDisabled={!file || checking}
        dirty={!!file}
        submitLabel="上传并使用"
        error={error}
        onSubmit={(e) => {
          e.preventDefault()
          void upload()
        }}
      >
        <div
          className="grid min-w-0 gap-3"
          onPaste={(e) => {
            if (e.clipboardData.files.length) {
              e.preventDefault()
              void choose(e.clipboardData.files)
            }
          }}
        >
          <input
            type="file"
            hidden
            ref={input}
            aria-label={linkIcon ? "选择图标文件" : "选择头像文件"}
            accept="image/jpeg,image/png,image/gif"
            onChange={(e) => {
              void choose(e.currentTarget.files)
              e.currentTarget.value = ""
            }}
          />
          <button
            type="button"
            aria-label={prompt}
            className="group flex w-full min-w-0 flex-col items-center gap-3 rounded-xl border border-dashed bg-muted/30 px-3 py-5 transition-colors outline-none hover:border-primary/50 hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring disabled:cursor-wait data-[dragging=true]:border-primary data-[dragging=true]:bg-primary/5 [&>*]:pointer-events-none"
            data-dragging={dragging}
            onDragOver={(e) => {
              e.preventDefault()
              if (!busy) setDragging(true)
            }}
            onDragLeave={() => setDragging(false)}
            onDrop={(e) => {
              e.preventDefault()
              setDragging(false)
              void choose(e.dataTransfer.files)
            }}
            onClick={() => input.current?.click()}
          >
            <span className="relative block size-24 rounded-full bg-card shadow-sm ring-4 ring-card [&>span]:size-full">
              {!file && <NameAvatar large name={name} src={avatar} />}
              <canvas
                ref={canvas}
                width={240}
                height={240}
                hidden={!file}
                className="size-full rounded-full"
                role="img"
                aria-label={linkIcon ? "链接图标预览" : "新头像预览"}
              />
            </span>
            <span className="flex items-center gap-1.5 text-sm font-medium text-primary">
              <ImagePlus className="size-4" aria-hidden="true" />
              {checking ? "正在读取…" : dragging ? "松开以预览" : prompt}
            </span>
            <span className="text-xs leading-5 text-muted-foreground">
              <span className="hidden sm:block">
                也可将图片拖到这里或直接粘贴
              </span>
              PNG、JPEG、GIF · 最大 5 MB · 宽高不超过 4096 像素
            </span>
          </button>
          {file && (
            <div
              className="flex min-w-0 items-center gap-2 text-xs"
              role="status"
            >
              <span className="min-w-0 flex-1 truncate" title={file.name}>
                {file.name}
              </span>
              <span className="text-muted-foreground">
                {fileSize(file.size)}
              </span>
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label="清除已选图片"
                onClick={clear}
              >
                <X className="size-4" aria-hidden="true" />
              </Button>
            </div>
          )}
          <p className="flex items-start gap-1.5 text-xs leading-5 text-muted-foreground">
            <Globe className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
            上传后原图可通过链接公开访问，请勿使用私密图片。
            {linkIcon && "请保存个人资料以应用图标。"}
          </p>
        </div>
      </RecordForm>
    </RecordDialog>
  )
}

export function PhoneCode({
  required,
  phone,
  code,
  set,
  token,
  onExpired,
}: {
  required: boolean
  phone: string
  code: string
  set: (s: string) => void
  token: string
  onExpired: (t: string) => void
}) {
  const recipient = smsRecipient(phone)
  const wait = useSyncExternalStore(subscribeCodeCooldown, () =>
    codeCooldown(recipient)
  )
  const [error, setError] = useState("")
  async function send() {
    setError("")
    try {
      await requestCode(recipient, async () => {
        await request("/me/phone-code", {
          method: "POST",
          token,
          body: { phone },
        })
        return { interval: 60 }
      })
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onExpired(token)
      else
        setError(e instanceof ApiError ? e.message : "发送失败，请稍后再试。")
    }
  }
  return (
    <div className="grid gap-2">
      <div className="flex gap-2">
        <Input
          aria-label="短信验证码"
          placeholder="短信验证码"
          autoComplete="one-time-code"
          inputMode="numeric"
          value={code}
          onChange={(e) => set(e.target.value.replace(/\D/g, "").slice(0, 8))}
          required={required}
        />
        <Button
          type="button"
          variant="outline"
          disabled={!!wait || !recipient}
          onClick={() => void send()}
        >
          {wait === "sending"
            ? "发送中…"
            : wait
              ? wait + " 秒后重发"
              : "获取验证码"}
        </Button>
      </div>
      {error && (
        <p className="text-sm text-destructive" role="alert">
          {error}
        </p>
      )}
    </div>
  )
}
