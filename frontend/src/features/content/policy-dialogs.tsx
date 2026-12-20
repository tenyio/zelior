import { useState } from "react"
import {
  Cloud,
  HardDrive,
  Plus,
  Pencil,
  Settings2,
  Trash2,
  ShieldCheck,
  X,
  ChevronDown,
} from "lucide-react"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
  DropdownMenuItem as Action,
} from "@/components/ui/dropdown-menu"
import { RecordDialog, RecordForm } from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { request, ApiError } from "@/lib/http"
import { Choose, Field, More } from "./controls"
import type { Panel } from "./attachment-dialogs"
import type { Folder, Provider, Library } from "./files"

const labels = { local: "本地存储", minio: "S3 对象存储" }
const helper = "text-xs font-normal leading-5 text-muted-foreground"

export function PolicyList({
  library,
  open,
  disabled,
}: {
  library: Library
  open: (panel?: Panel) => void
  disabled: boolean
}) {
  return (
    <RecordDialog
      title="存储策略"
      className="sm:max-w-xl"
      onClose={() => open()}
    >
      <div className="flex items-center justify-between gap-3">
        <span className={helper}>共 {library.policies.length} 个策略</span>
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button disabled={disabled} size="sm">
              <Plus />
              新建
              <ChevronDown />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <Action
              onSelect={() => open({ mode: "policy-edit", provider: "local" })}
            >
              <HardDrive />
              本地存储
            </Action>
            <Action
              onSelect={() => open({ mode: "policy-edit", provider: "minio" })}
            >
              <Cloud />
              S3 对象存储（MinIO）
            </Action>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <div className="divide-y rounded-lg border">
        {[...library.policies]
          .sort((a, b) => b.options.priority - a.options.priority)
          .map((row) => {
            const provider = row.provider ?? "local"
            const edit = () => open({ mode: "policy-edit", row, provider })
            return (
              <div
                key={row.id}
                className="flex min-w-0 items-center gap-2 p-2.5 text-sm sm:gap-3 sm:p-3"
              >
                <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-muted text-muted-foreground [&_svg]:size-4">
                  {provider === "local" ? <HardDrive /> : <Cloud />}
                </span>
                <button
                  className="grid min-w-0 flex-1 gap-0.5 text-left"
                  disabled={disabled}
                  onClick={edit}
                >
                  <span className="truncate font-medium" title={row.name}>
                    {row.name}
                  </span>
                  <span
                    className="truncate text-xs text-muted-foreground"
                    title={row.prefix}
                  >
                    {labels[provider]} ·{" "}
                    {row.prefix === "/" ? "/" : row.prefix + "/"}
                  </span>
                </button>
                <div className="grid justify-items-end gap-0.5 text-xs text-muted-foreground">
                  <span>
                    {row.configured ? row.count + " 个附件" : "未配置"}
                  </span>
                  <span>
                    {row.options.hidden
                      ? "上传时隐藏"
                      : "优先级 " + row.options.priority}
                  </span>
                </div>
                <More label={row.name + " 操作"} disabled={disabled}>
                  <Action onSelect={edit}>
                    <Settings2 />
                    编辑
                  </Action>
                  <Action
                    onSelect={() => open({ mode: "folder", policy: true, row })}
                  >
                    <Pencil />
                    重命名
                  </Action>
                  <Action
                    disabled={row.count > 0}
                    variant="destructive"
                    onSelect={() =>
                      open({ mode: "remove-folder", policy: true, row })
                    }
                  >
                    <Trash2 />
                    {row.count ? "含有附件，无法删除" : "删除"}
                  </Action>
                </More>
              </div>
            )
          })}
      </div>
    </RecordDialog>
  )
}
const directoryExample = "/files/${year}/${month}"
function TemplateHelp({ directory = false }: { directory?: boolean }) {
  return (
    <details className="text-xs text-muted-foreground">
      <summary className="cursor-pointer">
        {directory ? "查看目录占位符" : "查看文件名占位符"}
      </summary>
      <div className="mt-2 space-y-1 rounded-md bg-muted p-3 leading-5 wrap-anywhere">
        {directory && (
          <p>
            用 / 分隔目录，固定部分支持英文、数字、下划线和短横线。例如{" "}
            <code>/files/2026/01</code>。
          </p>
        )}
        {!directory && (
          <p>
            原名（不含扩展名）<code>{"${origin-filename}"}</code>
          </p>
        )}
        <p>
          日期和时间{" "}
          <code>
            {directory
              ? "${year}/${month}/${day}/${hour}-${minute}-${second}-${millisecond}"
              : "${year}-${month}-${day} ${hour}:${minute}:${second}.${millisecond}"}
          </code>
        </p>
        <p>
          星期 <code>{"${weekday}"}</code>（周一为 1）
        </p>
        <p>
          秒、毫秒时间戳 <code>{"${timestamp-sec} ${timestamp-ms}"}</code>
        </p>
        <p>
          UUID <code>{"${uuid-with-dash} ${uuid-no-dash}"}</code>
        </p>
        <p>随机字母、数字、字母数字组合（数字代表长度）</p>
        <code>
          {"${random-alphabetic:6} ${random-num:4} ${random-alphanumeric:8}"}
        </code>
      </div>
    </details>
  )
}
function titleOf(provider: Provider) {
  return provider === "minio" ? "S3 对象存储（MinIO）" : "本地存储"
}

export function PolicyEditor({
  row,
  provider,
  library,
  token,
  close,
  save,
  error,
  busy,
}: {
  row?: Folder
  provider: Provider
  library: Library
  token: string
  close: () => void
  save: (body: object) => void
  error: string
  busy: boolean
}) {
  const opts = row?.options
  const connection = row?.custom
  const remote = provider === "minio"
  const used = !!row?.count
  const [directory, setDirectory] = useState(row?.prefix ?? "")
  const locationLocked = used && !!connection
  const [rename, setRename] = useState(opts?.rename || "keep")
  const [template, setTemplate] = useState(opts?.template ?? "")
  const [length, setLength] = useState(String(opts?.random_length || 6))
  const usesLength = [
    "origin-random",
    "date-random",
    "datetime-random",
    "alphabetic",
  ].includes(rename)
  const [suffixes, setSuffixes] = useState(
    () => opts?.suffixes?.map((rule, i) => ({ ...rule, id: i })) ?? []
  )
  const [working, setWorking] = useState(false)
  const [verified, setVerified] = useState(false)
  const [warning, setWarning] = useState("")
  const [rawEndpoint, setEndpoint] = useState(connection?.endpoint ?? "")
  const endpoint = rawEndpoint.trim().replace(/\/$/, "")
  const [bucket, setBucket] = useState(connection?.bucket ?? "")
  const [style, setStyle] = useState(connection?.style ?? "path")
  const needsKeys =
    remote &&
    (!connection ||
      connection.bucket !== bucket ||
      connection.endpoint !== endpoint ||
      connection.style !== style)
  const unavailable = remote && !library.can_store_keys
  function getConnection(form: FormData) {
    if (!remote) return undefined
    return {
      endpoint,
      bucket,
      style,
      access_key: form.get("access_key"),
      secret_key: form.get("secret_key"),
      region: form.get("region"),
      agent: form.get("agent"),
    }
  }
  async function verify(form: HTMLFormElement) {
    const controls = form.querySelectorAll<
      HTMLInputElement | HTMLSelectElement
    >("[data-s3] input, [data-s3] select")
    for (const input of controls) if (!input.reportValidity()) return
    const body = new FormData(form)
    setWorking(true)
    setWarning("")
    setVerified(false)
    try {
      await request("/storage-policies/verify", {
        method: "POST",
        token,
        body: {
          id: row?.id,
          version: row?.version,
          connection: getConnection(body),
        },
      })
      setVerified(true)
    } catch (err) {
      setWarning(
        err instanceof ApiError ? err.message : "无法验证，请检查对象存储连接。"
      )
    } finally {
      setWorking(false)
    }
  }
  return (
    <RecordDialog
      title={(row ? "编辑策略 · " : "新建策略 · ") + titleOf(provider)}
      onClose={close}
      busy={busy || working}
      className="sm:max-w-xl"
    >
      <RecordForm
        busy={busy || working}
        error={warning || error}
        submitDisabled={unavailable}
        onCancel={close}
        onSubmit={(e) => {
          e.preventDefault()
          const form = new FormData(e.currentTarget)
          if (unavailable) return
          const options = {
            priority: Number(form.get("priority")),
            hidden: form.has("hidden"),
            rename,
            template: rename === "custom" ? template.trim() : undefined,
            random_length: usesLength ? Number(length) : undefined,
            duplicate: form.get("duplicate"),
            domain: String(form.get("domain") ?? "")
              .trim()
              .replace(/\/+$/, ""),
            suffixes: suffixes.map(({ extensions, query }) => ({
              extensions: extensions.trim(),
              query: query.trim(),
            })),
            thumbnail: String(form.get("thumbnail") ?? "").trim(),
          }
          save({
            name: form.get("name"),
            prefix: directory.trim() || "/",
            provider,
            options,
            connection: getConnection(form),
            version: row?.version,
          })
        }}
      >
        <div
          className="grid min-w-0 gap-4"
          onChange={() => {
            setVerified(false)
            setWarning("")
          }}
        >
          <Field label="名称">
            <Input
              autoFocus
              required
              name="name"
              defaultValue={row?.name}
              maxLength={80}
            />
          </Field>
          <label className="flex items-center gap-2 text-sm">
            <input
              className="size-4 accent-primary"
              type="checkbox"
              name="hidden"
              defaultChecked={opts?.hidden}
            />
            在上传界面隐藏
          </label>
          <Field label="上传界面显示优先级">
            <Input
              type="number"
              min={-1000000}
              max={1000000}
              name="priority"
              defaultValue={opts?.priority ?? 0}
              required
            />
            <span className={helper}>
              数字越大，位置越靠前。上传时优先使用上次的选择。
            </span>
          </Field>
          <h3 className="border-t pt-4 text-sm font-semibold">策略配置</h3>
          {remote && (
            <>
              <div data-s3 className="grid min-w-0 gap-4">
                <Field label="Bucket 桶名称">
                  <Input
                    value={bucket}
                    onChange={(e) => setBucket(e.target.value)}
                    readOnly={locationLocked}
                    placeholder="my-bucket"
                    required
                    maxLength={63}
                  />
                </Field>
                <Field label="Endpoint 访问地址">
                  <Input
                    type="url"
                    name="endpoint"
                    placeholder="https://s3.example.com"
                    value={rawEndpoint}
                    readOnly={locationLocked}
                    onChange={(e) => setEndpoint(e.target.value)}
                    onBlur={() => setEndpoint(endpoint)}
                    autoComplete="off"
                    spellCheck={false}
                    required
                    maxLength={512}
                  />
                  <span className={helper}>
                    输入带 http:// 或 https://
                    的服务地址，可包含端口，不含桶名和路径。
                  </span>
                </Field>
                <Field label="Endpoint 访问风格">
                  <Choose
                    value={style}
                    disabled={locationLocked}
                    onChange={(e) => setStyle(e.target.value as typeof style)}
                  >
                    <option value="path">Path Style（MinIO）</option>
                    <option value="virtual">Virtual Hosted Style</option>
                  </Choose>
                </Field>
                {unavailable && (
                  <p className="text-sm text-destructive">
                    暂时无法加密存储凭据，请检查服务状态。
                  </p>
                )}
                {(["access_key", "secret_key"] as const).map((k) => (
                  <Field
                    key={k}
                    label={
                      k === "access_key" ? "Access Key ID" : "Access Key Secret"
                    }
                  >
                    <Input
                      name={k}
                      type="password"
                      required={needsKeys}
                      autoComplete="new-password"
                      maxLength={k === "access_key" ? 256 : 512}
                      placeholder={
                        needsKeys ? "请输入" : "两项均留空则保留原密钥"
                      }
                    />
                  </Field>
                ))}
                <div className="grid min-w-0 gap-4 sm:grid-cols-2">
                  <Field label="Region">
                    <Input
                      name="region"
                      defaultValue={connection?.region}
                      maxLength={64}
                      placeholder="自动识别"
                    />
                  </Field>
                  <Field label="自定义 User-Agent">
                    <Input
                      name="agent"
                      defaultValue={connection?.agent}
                      maxLength={120}
                      placeholder="应用名/版本"
                    />
                  </Field>
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Button
                  type="button"
                  variant="outline"
                  disabled={unavailable || working}
                  onClick={(e) => void verify(e.currentTarget.form!)}
                >
                  <ShieldCheck />
                  {working ? "正在验证…" : "验证对象存储"}
                </Button>
                {verified && (
                  <span role="status" className="text-sm text-emerald-600">
                    存储桶可访问
                  </span>
                )}
              </div>
            </>
          )}
          <Field label="上传目录">
            <Input
              name="prefix"
              maxLength={128}
              spellCheck={false}
              autoComplete="off"
              value={directory}
              onChange={(e) => setDirectory(e.target.value)}
              placeholder={directoryExample}
            />
            <span className={helper}>
              相对于{remote ? "存储桶" : "附件根目录"}
              ，留空存入根目录。公开链接使用此目录和重命名后的文件名。
              {used && "修改只影响新上传的文件。"}
            </span>
          </Field>
          <div className="-mt-2 flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
            <span className="text-muted-foreground">按年月归档</span>
            <button
              type="button"
              className="rounded bg-muted px-1.5 py-1 font-mono text-primary hover:underline focus-visible:ring-2 focus-visible:ring-ring"
              onClick={() => setDirectory(directoryExample)}
              title="填入按年月归档的目录"
            >
              {directoryExample}
            </button>
          </div>
          <TemplateHelp directory />
          <Field label="上传时重命名文件方式">
            <Choose
              name="rename"
              value={rename}
              onChange={(e) => setRename(e.target.value)}
            >
              <option value="keep">保留原文件名</option>
              <option value="custom">自定义文件名模板</option>
              <option value="uuid">使用 UUID</option>
              <option value="timestamp-ms">使用毫秒时间戳</option>
              <option value="origin-random">使用原文件名 + 随机字母</option>
              <option value="date-random">使用日期 + 随机字母</option>
              <option value="datetime-random">使用日期时间 + 随机字母</option>
              <option value="alphabetic">使用随机字母</option>
              {opts?.rename === "random" && (
                <option value="random">随机名称（旧版）</option>
              )}
              {opts?.rename === "timestamp" && (
                <option value="timestamp">时间戳（旧版）</option>
              )}
            </Choose>
          </Field>
          {rename === "custom" && (
            <>
              <Field label="自定义文件名模板">
                <Input
                  required
                  name="template"
                  value={template}
                  onChange={(e) => setTemplate(e.target.value)}
                  maxLength={512}
                  placeholder="${year}-${month}-${day}-${random-alphabetic:6}"
                  spellCheck={false}
                />
                <span className={helper}>
                  自动保留原扩展名。请勿包含目录分隔符，生成的文件名最长 255
                  个字符。
                </span>
              </Field>
              <TemplateHelp />
            </>
          )}
          {usesLength && (
            <Field label="随机字母长度">
              <Input
                required
                name="random_length"
                type="number"
                min={1}
                max={128}
                value={length}
                onChange={(e) => setLength(e.target.value)}
              />
              <span className={helper}>
                生成 1 至 128 位小写英文字母，保留原扩展名。
              </span>
            </Field>
          )}
          <Field label="重复文件名处理方式">
            <Choose
              name="duplicate"
              defaultValue={row ? opts?.duplicate || "keep" : "alphanumeric"}
            >
              <option value="alphanumeric">加随机字母数字后缀</option>
              <option value="alphabetic">加随机字母后缀</option>
              <option value="reject">报错不上传</option>
              <option value="keep">允许同名，独立保存</option>
              {opts?.duplicate === "suffix" && (
                <option value="suffix">添加随机后缀（旧版）</option>
              )}
            </Choose>
          </Field>
          <h3 className="border-t pt-4 text-sm font-semibold">公开链接</h3>
          <Field label="绑定域名（CDN）">
            <Input
              type="url"
              name="domain"
              maxLength={512}
              placeholder="https://cdn.example.com"
              defaultValue={opts?.domain}
            />
            <span className={helper}>
              {remote ? (
                <>
                  可包含桶名，例如 <code>http://localhost:9000/zelior</code>
                  。直连私有桶时将使用站内链接。
                </>
              ) : (
                "请将绑定地址下的文件请求转发到本站，留空使用当前站点。"
              )}
            </span>
          </Field>
          <div className="grid gap-2">
            <div className="flex items-center justify-between text-sm font-medium">
              网址后缀
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={suffixes.length >= 20}
                onClick={() =>
                  setSuffixes([
                    ...suffixes,
                    {
                      id: (suffixes.at(-1)?.id ?? 0) + 1,
                      extensions: "",
                      query: "",
                    },
                  ])
                }
              >
                <Plus />
                添加
              </Button>
            </div>
            <p className={helper}>
              按扩展名匹配，多个用英文逗号分隔，只使用首条匹配规则。
            </p>
            {suffixes.map((rule) => (
              <div key={rule.id} className="flex min-w-0 gap-1">
                <Input
                  aria-label="扩展名"
                  className="w-1/3"
                  placeholder="jpg,png"
                  required
                  value={rule.extensions}
                  onChange={(e) =>
                    setSuffixes(
                      suffixes.map((r) =>
                        r === rule ? { ...r, extensions: e.target.value } : r
                      )
                    )
                  }
                />
                <Input
                  className="min-w-0 flex-1"
                  aria-label="后缀参数"
                  placeholder="?format=webp"
                  required
                  value={rule.query}
                  onChange={(e) =>
                    setSuffixes(
                      suffixes.map((r) =>
                        r === rule ? { ...r, query: e.target.value } : r
                      )
                    )
                  }
                />
                <Button
                  type="button"
                  aria-label="移除规则"
                  size="icon"
                  variant="ghost"
                  onClick={() =>
                    setSuffixes(suffixes.filter((r) => r !== rule))
                  }
                >
                  <X />
                </Button>
              </div>
            ))}
          </div>
          <Field label="缩略图参数">
            <Input
              name="thumbnail"
              maxLength={512}
              placeholder="?width={width}"
              defaultValue={opts?.thumbnail}
            />
            <span className={helper}>
              需要 CDN 支持图片处理。参数以 ? 开头，用 {"{width}"}{" "}
              代表缩略图宽度。
            </span>
          </Field>
        </div>
      </RecordForm>
    </RecordDialog>
  )
}
