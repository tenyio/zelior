import { useEffect, useState, type ReactNode } from "react"
import {
  Globe,
  CirclePlus,
  Images,
  Link2,
  Paintbrush,
  Pencil,
  Trash2,
  Upload,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogFooter,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Textarea } from "@/components/ui/textarea"
import { ImageLibraryDialog } from "@/features/content/image-library-dialog"
import { api, ApiError, mutationFailure } from "@/lib/api"
import {
  defaultBrand,
  defaultSite,
  validLogo,
  type SiteInfo,
  type BrandSettings,
} from "@/lib/brand"
import type { SettingsProps } from "./types"

const logos = [
  ["login_logo", "登录页 Logo", "建议宽度 288px。留空使用 Zelior 标志。"],
  [
    "console_logo",
    "控制台 Logo",
    "建议使用横向图片。侧栏按宽度等比缩放，居中显示 80px 高的区域。图片显示不全时可调小下方比例。留空使用默认标志和后台名称。",
  ],
  [
    "console_dark",
    "控制台 Logo（深色）",
    "深色模式下使用，留空沿用控制台 Logo。",
  ],
  [
    "compact_logo",
    "控制台小尺寸 Logo",
    "侧栏折叠和手机顶栏使用，建议尺寸 64 × 64px。留空沿用控制台 Logo。",
  ],
  [
    "compact_dark",
    "控制台小尺寸 Logo（深色）",
    "深色模式下使用，留空沿用控制台小尺寸 Logo。",
  ],
] as const

function useEditor<T extends object>(
  { token, onExpired, onAccessChange }: SettingsProps,
  scope: "brand" | "site",
  defaults: T
) {
  const [saved, setSaved] = useState<{
    value: T
    version: number
  }>()
  const [draft, setDraft] = useState<T>()
  const [revision, reload] = useState(0)
  const [saving, setSaving] = useState(false)
  const [failure, setFailure] = useState<{ message: string; stale?: boolean }>()
  const [notice, setNotice] = useState(false)
  useEffect(() => {
    const c = new AbortController()
    void api
      .themeConfig<T>(token, scope, c.signal)
      .then((result) => {
        if (!c.signal.aborted)
          setSaved({ ...result, value: { ...defaults, ...result.value } })
      })
      .catch((e: unknown) => {
        if (c.signal.aborted) return
        if (e instanceof ApiError && e.status === 401) onExpired(token)
        else setFailure({ message: "无法读取设置。" })
      })
    return () => c.abort()
  }, [token, onExpired, revision, scope, defaults])
  const dirty =
    !!draft &&
    !!saved &&
    Object.keys(defaults).some(
      (k) => draft[k as keyof T] !== saved.value[k as keyof T]
    )
  function reset() {
    setDraft(undefined)
    setFailure(undefined)
    setNotice(false)
    if (!saved || failure?.stale) {
      setSaved(undefined)
      reload((v) => v + 1)
    }
  }
  async function save() {
    if (!draft || !saved || saving || failure?.stale || !dirty) return
    setSaving(true)
    setFailure(undefined)
    try {
      const next = await api.saveThemeConfig(token, scope, {
        version: saved.version,
        value: draft,
      })
      setSaved({ ...next, value: { ...defaults, ...next.value } })
      setDraft(undefined)
      setNotice(true)
      onAccessChange()
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) onExpired(token)
      else setFailure(mutationFailure(e))
    } finally {
      setSaving(false)
    }
  }
  return {
    value: draft ?? saved?.value,
    editing: !!draft,
    dirty,
    saving,
    notice,
    failure,
    reset,
    save,
    change: (value: T) => {
      setDraft(value)
      setNotice(false)
    },
  }
}

export function useBrandEditor(props: SettingsProps) {
  return useEditor(props, "brand", defaultBrand)
}
export function useSiteEditor(props: SettingsProps) {
  return useEditor(props, "site", defaultSite)
}
type EditorProps<T extends object> = {
  editor: ReturnType<typeof useEditor<T>>
  access: SettingsProps
}

function EditorCard<T extends object>({
  editor,
  access,
  id,
  title,
  valid = true,
  children,
}: EditorProps<T> & {
  id: "site" | "brand"
  title: string
  valid?: boolean
  children: (value: T) => ReactNode
}) {
  const Icon = id === "site" ? Globe : Paintbrush
  const { value, editing, saving, dirty, change, failure } = editor
  return (
    <section
      id={"setting-" + id}
      data-setting={id}
      aria-label={title}
      className="surface min-w-0 scroll-mt-20 overflow-hidden"
    >
      <div className="flex min-h-[49px] items-center gap-2 border-b px-4 py-2.5 sm:px-5">
        <h2 className="flex items-center gap-2 text-base font-semibold">
          <Icon className="size-4 text-muted-foreground" />
          {title}
        </h2>
        {editor.notice && (
          <span role="status" className="text-xs text-muted-foreground">
            已保存
          </span>
        )}
        {value &&
          access.can("system:settings:update") &&
          (editing ? (
            <>
              <Button
                size="sm"
                variant="outline"
                className="ml-auto"
                disabled={saving}
                onClick={editor.reset}
              >
                {failure?.stale ? "放弃并重新加载" : "取消"}
              </Button>
              <Button
                size="sm"
                aria-label={"保存" + title}
                disabled={!valid || !dirty || saving || failure?.stale}
                onClick={() => void editor.save()}
              >
                {saving ? "正在保存…" : "保存"}
              </Button>
            </>
          ) : (
            <Button
              variant="ghost"
              size="icon-sm"
              title={"编辑" + title}
              aria-label={"编辑" + title}
              className="ml-auto"
              onClick={() => change(value)}
            >
              <Pencil />
            </Button>
          ))}
      </div>
      {failure && (
        <div
          role="alert"
          className="flex items-center gap-3 px-4 py-3 text-sm text-destructive"
        >
          {failure.message}
          {!value && (
            <Button variant="outline" size="sm" onClick={editor.reset}>
              重试
            </Button>
          )}
        </div>
      )}
      {!value && !failure && (
        <p className="px-4 py-3 text-sm text-muted-foreground">加载中…</p>
      )}
      {value && (
        <fieldset
          disabled={saving}
          className="min-w-0 divide-y px-4 text-sm sm:px-5"
        >
          {children(value)}
        </fieldset>
      )}
    </section>
  )
}

const siteImages = [
  ["logo", "浅色主题 Logo", "用于站点首页。建议使用透明背景的横向图片。"],
  ["dark_logo", "深色主题 Logo", "留空时沿用浅色主题 Logo。"],
  ["favicon", "Favicon", "浏览器标签页图标，建议使用正方形 ICO 或 PNG 图片。"],
] as const

export function SiteSection({ editor, access }: EditorProps<SiteInfo>) {
  const { editing, change } = editor
  const valid = !!editor.value?.title.trim()
  return (
    <EditorCard
      editor={editor}
      access={access}
      id="site"
      title="基本设置"
      valid={valid}
    >
      {(value) => (
        <>
          {(
            [
              ["title", "站点标题", 80],
              ["subtitle", "站点副标题", 160],
            ] as const
          ).map(([key, label, max]) => (
            <label
              key={key}
              className={
                editing
                  ? "grid gap-2 py-4"
                  : "flex min-h-12 items-center justify-between gap-4 py-2"
              }
            >
              <span className="shrink-0">
                {label}
                {key === "title" && editing && (
                  <span aria-hidden className="text-destructive">
                    {" "}
                    *
                  </span>
                )}
              </span>
              {editing ? (
                <>
                  <Input
                    aria-label={label}
                    required={key === "title"}
                    maxLength={max}
                    value={value[key]}
                    aria-invalid={key === "title" && !valid}
                    onChange={(e) =>
                      change({ ...value, [key]: e.target.value })
                    }
                  />
                  {key === "title" && !valid && (
                    <span role="alert" className="text-xs text-destructive">
                      请填写站点标题。
                    </span>
                  )}
                </>
              ) : (
                <span className="min-w-0 text-right wrap-anywhere text-muted-foreground">
                  {value[key] || "未设置"}
                </span>
              )}
            </label>
          ))}
          {siteImages.map(([key, label, hint]) => (
            <LogoRow
              key={key}
              label={label}
              hint={hint}
              editing={editing}
              access={access}
              value={value[key]}
              change={(src) => change({ ...value, [key]: src })}
            />
          ))}
        </>
      )}
    </EditorCard>
  )
}

export function BrandSection({ editor, access }: EditorProps<BrandSettings>) {
  const { editing, change } = editor
  return (
    <EditorCard editor={editor} access={access} id="brand" title="品牌信息">
      {(value) => (
        <>
          {logos.map(([key, label, hint]) => (
            <div key={key} className="divide-y">
              <LogoRow
                label={label}
                hint={hint}
                editing={editing}
                access={access}
                value={value[key]}
                change={(src) => change({ ...value, [key]: src })}
              />
              {key === "console_logo" && (
                <label className="flex min-h-12 flex-wrap items-center justify-between gap-3 py-3">
                  控制台 Logo 大小
                  <span className="flex min-w-0 items-center gap-2 text-muted-foreground">
                    {editing && (
                      <input
                        aria-label="控制台 Logo 大小"
                        type="range"
                        min={10}
                        max={100}
                        className="w-32 max-w-full accent-primary sm:w-52"
                        value={value.logo_size}
                        onChange={(e) =>
                          change({
                            ...value,
                            logo_size: e.target.valueAsNumber,
                          })
                        }
                      />
                    )}
                    <span className="w-10 text-right tabular-nums">
                      {value.logo_size}%
                    </span>
                  </span>
                </label>
              )}
            </div>
          ))}
          <label className="flex min-h-12 items-center justify-between gap-3 py-3">
            显示控制台页脚信息
            {editing ? (
              <input
                type="checkbox"
                className="size-4 cursor-pointer accent-primary"
                checked={value.show_footer}
                onChange={(e) =>
                  change({ ...value, show_footer: e.target.checked })
                }
              />
            ) : (
              <span className="text-muted-foreground">
                {value.show_footer ? "已开启" : "已关闭"}
              </span>
            )}
          </label>
          {value.show_footer && (
            <label
              className={
                editing
                  ? "grid gap-2 py-4"
                  : "flex min-h-12 items-center justify-between gap-2 py-3"
              }
            >
              自定义页脚信息
              {editing ? (
                <>
                  <Textarea
                    aria-label="自定义页脚信息"
                    rows={4}
                    maxLength={4096}
                    className="font-mono text-sm"
                    value={value.footer}
                    onChange={(e) =>
                      change({ ...value, footer: e.target.value })
                    }
                    placeholder="© Zelior"
                  />
                  <span className="text-xs text-muted-foreground">
                    支持文字、链接和基础 HTML 排版。留空显示默认版权信息。
                  </span>
                </>
              ) : (
                <span className="text-muted-foreground">
                  {value.footer.trim()
                    ? value.footer.trim().split("\n").length + " 行"
                    : "默认版权信息"}
                </span>
              )}
            </label>
          )}
        </>
      )}
    </EditorCard>
  )
}

type LogoProps = {
  label: string
  value: string
  access: SettingsProps
  change: (src: string) => void
}
function LogoRow({
  label,
  hint,
  value,
  editing,
  access,
  change,
}: LogoProps & { hint: string; editing: boolean }) {
  return (
    <div
      className={
        editing
          ? "grid gap-2 py-4"
          : "flex min-h-12 items-center justify-between gap-3 py-2"
      }
    >
      <span>{label}</span>
      {editing ? (
        <>
          <LogoPicker
            label={label}
            value={value}
            access={access}
            change={change}
          />
          <span className="text-xs leading-relaxed text-muted-foreground">
            {hint}
          </span>
        </>
      ) : value ? (
        <a
          href={value}
          target="_blank"
          rel="noreferrer"
          aria-label={"查看" + label}
        >
          <img
            className="h-7 max-w-32 rounded border object-contain"
            alt={label}
            referrerPolicy="no-referrer"
            src={value}
          />
        </a>
      ) : (
        <span className="text-muted-foreground">未设置</span>
      )}
    </div>
  )
}

function LogoPicker({ label, value, change, access }: LogoProps) {
  const [action, setAction] = useState<"library" | "upload" | "link">()
  const [link, setLink] = useState("")
  function select(src: string) {
    change(src)
    setAction(undefined)
  }
  const valid = validLogo(link.trim()) && !!link.trim()
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button
            type="button"
            className="grid size-20 cursor-pointer place-items-center overflow-hidden rounded-lg border border-dashed text-muted-foreground outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
            aria-label={(value ? "更换" : "添加") + label}
          >
            {value ? (
              <img
                src={value}
                alt={label}
                referrerPolicy="no-referrer"
                className="size-full min-h-0 object-contain"
              />
            ) : (
              <CirclePlus className="size-4" />
            )}
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start">
          {access.can("content:attachment:list") &&
            access.can("content:attachment:upload") && (
              <DropdownMenuItem onSelect={() => setAction("upload")}>
                <Upload />
                上传
              </DropdownMenuItem>
            )}
          {access.can("content:attachment:list") && (
            <DropdownMenuItem onSelect={() => setAction("library")}>
              <Images />
              从附件库选择
            </DropdownMenuItem>
          )}
          <DropdownMenuItem
            onSelect={() => {
              setLink(value)
              setAction("link")
            }}
          >
            <Link2 />
            输入链接
          </DropdownMenuItem>
          {value && (
            <DropdownMenuItem variant="destructive" onSelect={() => select("")}>
              <Trash2 />
              移除图片
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      {(action === "library" || action === "upload") && (
        <ImageLibraryDialog
          access={access}
          select={select}
          close={() => setAction(undefined)}
          uploadFirst={action === "upload"}
        />
      )}
      {action === "link" && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open) setAction(undefined)
          }}
        >
          <DialogContent aria-describedby={undefined}>
            <DialogTitle>输入{label}链接</DialogTitle>
            <form
              className="grid gap-4"
              onSubmit={(e) => {
                e.preventDefault()
                if (valid) select(link.trim())
              }}
            >
              <Input
                autoFocus
                aria-label="图片链接"
                maxLength={2048}
                placeholder="https:// 或 / 开头的图片地址"
                value={link}
                onChange={(e) => setLink(e.target.value)}
              />
              {link && !valid && (
                <p role="alert" className="text-sm text-destructive">
                  请输入有效的 HTTP、HTTPS 或站内图片地址。
                </p>
              )}
              <DialogFooter>
                <Button
                  variant="outline"
                  type="button"
                  onClick={() => setAction(undefined)}
                >
                  取消
                </Button>
                <Button type="submit" disabled={!valid}>
                  确定
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        </Dialog>
      )}
    </>
  )
}
