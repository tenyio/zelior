import { useEffect, useState } from "react"
import { SelectionToolbar } from "@/components/shared/selection-toolbar"
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  CloudUpload,
  Cloud,
  Link2,
  Unlink,
  Copy,
  Database,
  Download,
  Folder,
  FolderInput,
  FolderOpen,
  Grid2x2,
  Layers,
  List,
  ListFilter,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Trash2,
  X,
} from "lucide-react"
import { PageHeader, HeaderButton } from "@/components/shared/page-header"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem as Action,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
} from "@/components/ui/dropdown-menu"
import { cn } from "@/lib/utils"
import { useContent, type ContentProps } from "./use-content"
import { More, Note, Choose } from "./controls"
import { AttachmentDialogs, Preview, type Panel } from "./attachment-dialogs"
import { publicURL, fileSize, type Library, type Attachment } from "./files"

import { resolveLinks } from "./share-links"

const empty = {
  month: "",
  state: "",
  q: "",
  group: "",
  policy: "",
  type: "",
  uploader: "",
  sort: "",
  page: "1",
  page_size: "20",
}
type Filters = typeof empty
function Filter({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: string
  options: string[][]
  onChange: (value: string) => void
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          aria-label={label + "筛选"}
          className={cn(
            "min-w-0 gap-1 px-2 text-muted-foreground @max-3xl:justify-between @max-3xl:border-border",
            value && "bg-muted text-foreground"
          )}
        >
          <span className="max-w-28 truncate">
            {options.find(([id]) => id === value)?.[1] ?? label}
          </span>
          <ChevronDown className="size-3" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuRadioGroup value={value} onValueChange={onChange}>
          <DropdownMenuRadioItem value="">
            {label === "排序" ? "最新上传" : "全部" + label}
          </DropdownMenuRadioItem>
          {options.map(([id, name]) => (
            <DropdownMenuRadioItem key={id} value={id}>
              <span className="max-w-52 truncate">{name}</span>
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
export default function Attachments(props: ContentProps) {
  return <AttachmentBrowser {...props} s3={false} />
}
export function AttachmentBrowser({
  s3,
  ...props
}: ContentProps & { s3: boolean }) {
  const { can, accountID } = props
  const [filters, setFilters] = useState(empty)
  const [search, setSearch] = useState("")
  const [expanded, setExpanded] = useState(false)
  const [panel, setPanel] = useState<Panel>()
  const [checked, setChecked] = useState<Attachment[]>([])
  const [feedback, setFeedback] = useState("")
  const key = (s3 ? "zelior.s3." : "zelior.attachments.") + accountID
  const [grid, setGrid] = useState(
    () => localStorage.getItem(key + ".view") === "grid"
  )
  const client = useContent<Library>(
    (s3 ? "/s3-associations?" : "/attachments?") + new URLSearchParams(filters),
    props
  )
  const { data, loading, busy, reload, loadError, setError } = client
  const upload = !s3 && can("content:attachment:upload"),
    groups = !s3 && can("content:attachment:group"),
    update = !s3 && can("content:attachment:update"),
    remove = !s3 && can("content:attachment:delete"),
    policies = !s3 && can("content:attachment:policy")
  const detach = !s3 && can("content:attachment:detach")
  const associate = s3 && can("content:s3:associate")
  const destination = s3 && filters.group !== "0" ? filters.group : ""
  const destinationName = data?.groups.find((g) => g.id === destination)?.name
  const missingGroup = !!destination && !destinationName && !loading
  const disabled = loading || busy || missingGroup
  const files = data?.files ?? []
  const selectable = s3
    ? files.filter((file) => associate && file.s3_detached && !file.s3_problem)
    : files
  const selected = selectable.filter((file) => checked.includes(file))
  const s3Policies = new Set(
    data?.policies.filter((p) => p.provider === "minio").map((p) => p.id)
  )
  const detachable = detach
    ? selected.filter((file) => s3Policies.has(file.policy_id))
    : []
  const page = Number(filters.page),
    size = Number(filters.page_size)
  const last = Math.max(1, Math.ceil((data?.total ?? 0) / size))
  function filter(next: Partial<Filters>) {
    setChecked([])
    setFeedback("")
    setFilters((prev) => ({ ...prev, page: "1", ...next }))
  }
  useEffect(() => {
    if (search === filters.q || panel) return
    const timeout = setTimeout(() => {
      setChecked([])
      setFilters((prev) => ({ ...prev, page: "1", q: search }))
    }, 300)
    return () => clearTimeout(timeout)
  }, [search, filters.q, panel])
  function open(panel?: Panel) {
    setError("")
    setPanel(panel)
    if (panel) setFeedback("")
  }
  function view(value: boolean) {
    setGrid(value)
    localStorage.setItem(key + ".view", value ? "grid" : "list")
  }
  async function copy(rows: Attachment[]) {
    try {
      const links = await resolveLinks(rows, data?.policies ?? [], props.token)
      await navigator.clipboard.writeText(
        links.map((item) => item.url).join("\n")
      )
      const count = links.filter((item) => item.fallback).length
      setFeedback(
        "已复制 " +
          rows.length +
          " 个公开链接" +
          (count ? "，其中 " + count + " 个使用站内地址" : "")
      )
    } catch {
      setFeedback("复制失败，请打开附件详情手动复制。")
    }
  }
  const hasFilter =
    filters.type ||
    filters.uploader ||
    filters.sort ||
    filters.policy ||
    filters.state
  return (
    <section
      className={cn(
        "flex min-w-0 flex-col gap-4 sm:gap-6",
        !!selected.length && "pb-20"
      )}
    >
      <PageHeader
        title={
          <>
            {s3 ? (
              <>
                <Cloud />
                S3 关联
              </>
            ) : (
              <>
                <FolderOpen />
                附件库
              </>
            )}
          </>
        }
        actions={
          policies
            ? [
                {
                  label: "存储策略",
                  icon: <Database />,
                  onClick: () => open({ mode: "policies" }),
                  disabled: !data || disabled,
                },
              ]
            : []
        }
      >
        {upload && (
          <HeaderButton
            variant="default"
            disabled={!data || disabled}
            onClick={() => open({ mode: "upload" })}
          >
            <CloudUpload />
            上传
          </HeaderButton>
        )}
      </PageHeader>
      <Note error={loadError} />
      {s3 &&
        data?.s3_warnings?.map((message) => (
          <Note key={message} error={message} />
        ))}
      <div
        className="@container min-w-0 rounded-xl border bg-card text-card-foreground shadow-sm"
        aria-busy={loading}
      >
        {s3 && (
          <div className="flex flex-wrap items-center gap-2 border-b bg-muted/20 px-3 py-3 @xl:px-4">
            <label className="flex min-w-0 items-center gap-2 text-sm font-medium">
              上传年月
              <Input
                type="month"
                aria-label="上传年月"
                className="w-auto min-w-0"
                max={data?.current_month}
                value={filters.month || data?.month || ""}
                onChange={(e) => filter({ month: e.target.value })}
              />
            </label>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!filters.month || filters.month === data?.current_month}
              onClick={() => filter({ month: "" })}
            >
              本月
            </Button>
            <Filter
              label="关联状态"
              value={filters.state}
              options={[
                ["linked", "已关联"],
                ["detached", "未关联"],
                ["new", "未登记"],
              ]}
              onChange={(state) => filter({ state })}
            />
            <span className="text-xs text-muted-foreground @4xl:ml-auto">
              {missingGroup ? (
                "所选分组已失效，请重新选择分组。"
              ) : (
                <>
                  首次关联归入「{destinationName ?? "未分组"}
                  」，恢复关联保留原分组。
                </>
              )}
            </span>
          </div>
        )}
        <div className="flex flex-wrap items-center gap-2 px-3 py-3 @xl:px-4">
          <Checkbox
            className="@max-sm:ml-1"
            aria-label={s3 ? "全选本页未关联附件" : "全选当前页"}
            checked={
              selected.length === 0
                ? false
                : selected.length === selectable.length
                  ? true
                  : "indeterminate"
            }
            onCheckedChange={(checked) => setChecked(checked ? selectable : [])}
            disabled={!selectable.length || disabled}
          />
          <label className="relative min-w-20 flex-1 @max-sm:order-first @max-sm:basis-full @3xl:max-w-72">
            <Search className="pointer-events-none absolute top-2 left-2 size-4 text-muted-foreground" />
            <Input
              type="search"
              className="pl-8"
              maxLength={128}
              aria-label="搜索附件"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="输入关键词搜索"
            />
          </label>
          <Button
            size="icon"
            className="@max-sm:ml-auto @3xl:hidden"
            variant={hasFilter || expanded ? "secondary" : "ghost"}
            aria-label="筛选附件"
            aria-expanded={expanded}
            onClick={() => setExpanded(!expanded)}
          >
            <ListFilter />
          </Button>
          <div
            className={cn(
              "order-last ml-auto grid w-full grid-cols-2 gap-1 @md:grid-cols-4 @3xl:order-none @3xl:flex @3xl:w-auto",
              !expanded && "hidden"
            )}
          >
            <Filter
              label="存储策略"
              value={filters.policy}
              options={data?.policies.map((row) => [row.id, row.name]) ?? []}
              onChange={(policy) => filter({ policy })}
            />
            <Filter
              label="类型"
              value={filters.type}
              options={[
                ["image", "图片"],
                ["video", "视频"],
                ["audio", "音频"],
                ["other", "其他"],
              ]}
              onChange={(type) => filter({ type })}
            />
            <Filter
              label="上传者"
              value={filters.uploader}
              options={data?.uploaders.map((u) => [u, u]) ?? []}
              onChange={(uploader) => filter({ uploader })}
            />
            <Filter
              label="排序"
              value={filters.sort}
              options={[
                ["oldest", "最早上传"],
                ["largest", "从大到小"],
                ["smallest", "从小到大"],
                ["name", "按名称"],
              ]}
              onChange={(sort) => filter({ sort })}
            />
            {hasFilter && (
              <Button
                variant="ghost"
                size="icon"
                className="col-span-full @max-3xl:w-full"
                aria-label="清除筛选"
                onClick={() =>
                  filter({
                    policy: "",
                    type: "",
                    uploader: "",
                    sort: "",
                    state: "",
                  })
                }
              >
                <X />
                <span className="hidden @max-3xl:inline">清除筛选</span>
              </Button>
            )}
          </div>
          <div className="flex rounded-lg bg-muted p-0.5">
            {[false, true].map((v) => (
              <Button
                variant="ghost"
                size="icon-sm"
                className="aria-pressed:bg-background aria-pressed:shadow-sm"
                key={String(v)}
                aria-label={v ? "网格视图" : "列表视图"}
                aria-pressed={grid === v}
                onClick={() => view(v)}
              >
                {v ? <Grid2x2 /> : <List />}
              </Button>
            ))}
          </div>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="刷新"
            disabled={disabled}
            onClick={() => {
              setChecked([])
              reload()
            }}
          >
            <RefreshCw className={cn(loading && "motion-safe:animate-spin")} />
          </Button>
        </div>
        {data && (
          <>
            <div className="grid grid-cols-2 gap-2 border-b px-3 pb-4 @lg:grid-cols-3 @xl:px-4 @3xl:grid-cols-4 @5xl:grid-cols-5">
              {[
                { id: "", name: "全部", row: undefined },
                { id: "0", name: "未分组", row: undefined },
                ...data.groups.map((row) => ({
                  id: row.id,
                  name: row.name,
                  row,
                })),
              ].map(({ id, name, row }) => (
                <div
                  key={id}
                  className={cn(
                    "flex min-w-0 items-center rounded-lg border pr-1 hover:bg-muted/60",
                    filters.group === id && "border-foreground/15 bg-muted"
                  )}
                >
                  <button
                    type="button"
                    className="flex h-11 min-w-0 flex-1 items-center gap-2 pl-3 text-sm font-medium [&_svg]:size-4 [&_svg]:shrink-0 [&_svg]:text-muted-foreground"
                    aria-pressed={filters.group === id}
                    title={name}
                    onClick={() => filter({ group: id })}
                  >
                    {id === "" ? (
                      <Layers />
                    ) : id === filters.group ? (
                      <FolderOpen />
                    ) : (
                      <Folder />
                    )}
                    <span className="truncate">{name}</span>
                  </button>
                  {row && groups && (
                    <More label={name + " 分组操作"} disabled={disabled}>
                      <Action
                        onSelect={() =>
                          open({ mode: "folder", policy: false, row })
                        }
                      >
                        <Pencil />
                        重命名
                      </Action>
                      <Action
                        variant="destructive"
                        onSelect={() =>
                          open({ mode: "remove-folder", policy: false, row })
                        }
                      >
                        <Trash2 />
                        删除分组
                      </Action>
                    </More>
                  )}
                </div>
              ))}
              {groups && (
                <Button
                  className="h-auto min-h-11 border-dashed text-muted-foreground"
                  variant="outline"
                  disabled={disabled}
                  onClick={() => open({ mode: "folder", policy: false })}
                >
                  <Plus />
                  新建分组
                </Button>
              )}
            </div>
            {feedback && (
              <p className="px-4 pt-2 text-sm" role="status">
                {feedback}
              </p>
            )}
            {!files.length ? (
              <div className="grid justify-items-center gap-2 px-4 py-16 text-center">
                <FolderOpen className="size-9 text-muted-foreground" />
                <strong className="text-sm">
                  {loading
                    ? "正在读取附件…"
                    : hasFilter || search || page > 1
                      ? "没有匹配的附件"
                      : s3
                        ? data.s3_warnings?.length
                          ? "未读取到附件，请查看扫描提示"
                          : data.policies.length
                            ? "该月暂无 S3 附件"
                            : "尚未配置 S3 存储策略"
                        : "暂无附件"}
                </strong>
                {hasFilter || search || page > 1 || filters.group ? (
                  <Button
                    variant="link"
                    onClick={() => {
                      setSearch("")
                      filter({ ...empty, month: filters.month })
                    }}
                  >
                    {s3 ? "查看当月全部附件" : "查看全部附件"}
                  </Button>
                ) : (
                  upload && (
                    <span className="text-sm text-muted-foreground">
                      点击右上角「上传」添加文件。
                    </span>
                  )
                )}
              </div>
            ) : (
              <div
                className={
                  grid
                    ? "grid grid-cols-3 gap-x-2 gap-y-3 p-3 @min-[27rem]:grid-cols-4 @xl:p-4 @min-[39rem]:grid-cols-6 @min-[55rem]:grid-cols-8 @min-[70rem]:grid-cols-10 @min-[81rem]:grid-cols-12"
                    : "divide-y"
                }
              >
                {files.map((file) => {
                  const active = selected.includes(file)
                  const detail = () => open({ mode: "detail", file })
                  return (
                    <div
                      key={
                        file.s3_new
                          ? file.policy_id + ":" + file.s3_path
                          : file.id
                      }
                      className={cn(
                        "relative min-w-0 items-center hover:bg-muted/40",
                        grid
                          ? "group/file flex flex-col overflow-hidden rounded-md bg-card ring-1 ring-border transition-shadow hover:shadow-sm"
                          : "flex gap-3 px-3 py-3 @xl:px-4",
                        active && "bg-muted/60 ring-primary/40",
                        active && grid && "ring-2 ring-primary"
                      )}
                    >
                      <Checkbox
                        className={cn(
                          grid &&
                            "absolute top-1.5 left-1.5 z-10 size-5 bg-background shadow-sm transition-opacity group-focus-within/file:opacity-100 group-hover/file:opacity-100 data-[state=checked]:opacity-100 pointer-fine:opacity-0"
                        )}
                        aria-label={"选择 " + file.name}
                        checked={active}
                        disabled={
                          disabled || (s3 && !selectable.includes(file))
                        }
                        onCheckedChange={(value) =>
                          setChecked(
                            value
                              ? [...selected, file]
                              : selected.filter((row) => row !== file)
                          )
                        }
                      />
                      <button
                        className={cn(
                          "grid shrink-0 place-items-center overflow-hidden rounded-md bg-muted text-muted-foreground [grid-template:100%/100%]",
                          grid
                            ? "aspect-[5/4] w-full rounded-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
                            : "size-10"
                        )}
                        aria-label={"预览 " + file.name}
                        disabled={disabled}
                        onClick={detail}
                      >
                        <Preview
                          file={file}
                          policies={data.policies}
                          grid={grid}
                        />
                      </button>
                      <button
                        className={
                          grid
                            ? "w-full min-w-0 px-2 py-1 text-center text-xs text-muted-foreground hover:text-foreground"
                            : "min-w-0 flex-1 text-left text-sm"
                        }
                        disabled={disabled}
                        onClick={detail}
                      >
                        <span
                          className="block truncate font-medium"
                          title={file.s3_path || file.name}
                        >
                          {file.name}
                        </span>
                        {!grid && (
                          <span className="block truncate text-xs text-muted-foreground">
                            {file.media_type.split(";")[0]} ·{" "}
                            {fileSize(file.size_bytes)}
                            {s3 &&
                              " · " +
                                (file.s3_new
                                  ? "未登记"
                                  : (data.groups.find(
                                      (g) => g.id === file.group_id
                                    )?.name ?? "未分组"))}
                          </span>
                        )}
                      </button>
                      {!grid && (
                        <div className="hidden w-[45%] grid-cols-[1fr_1fr_auto] gap-4 text-sm text-muted-foreground @2xl:grid">
                          <span className="truncate">
                            {
                              data.policies.find((p) => p.id === file.policy_id)
                                ?.name
                            }
                          </span>
                          <span className="truncate">
                            {file.s3_new
                              ? "未登记"
                              : file.uploader || "已删除用户"}
                          </span>
                          <time
                            title={new Date(file.created_at).toLocaleString()}
                          >
                            {new Date(file.created_at).toLocaleDateString()}
                          </time>
                        </div>
                      )}
                      {s3 ? (
                        file.s3_problem ? (
                          <span
                            title={file.s3_problem}
                            className={cn(
                              "shrink-0 text-xs text-muted-foreground",
                              grid && "mb-1"
                            )}
                          >
                            无法关联
                          </span>
                        ) : file.s3_detached && associate ? (
                          <Button
                            type="button"
                            size="sm"
                            variant="outline"
                            disabled={disabled}
                            className={cn(grid && "mb-1 h-7 text-xs")}
                            onClick={() =>
                              open({ mode: "associate", files: [file] })
                            }
                          >
                            {file.s3_new ? "关联" : "重新关联"}
                          </Button>
                        ) : (
                          <span
                            className={cn(
                              "inline-flex shrink-0 items-center gap-1 rounded-full bg-muted px-2 py-1 text-xs text-muted-foreground",
                              grid && "mb-1"
                            )}
                          >
                            {file.s3_detached ? (
                              file.s3_new ? (
                                "未登记"
                              ) : (
                                "未关联"
                              )
                            ) : (
                              <>
                                <Link2 className="size-3" />
                                已关联
                              </>
                            )}
                          </span>
                        )
                      ) : (
                        <More
                          className={
                            grid
                              ? "absolute top-1 right-1 size-6 rounded-md bg-background/90 shadow-sm transition-opacity group-focus-within/file:opacity-100 group-hover/file:opacity-100 data-[state=open]:opacity-100 pointer-fine:opacity-0"
                              : undefined
                          }
                          disabled={disabled}
                          label={file.name + " 操作"}
                        >
                          <Action onSelect={() => void copy([file])}>
                            <Copy />
                            复制链接
                          </Action>
                          <Action asChild>
                            <a href={publicURL(file)} download={file.name}>
                              <Download />
                              下载
                            </a>
                          </Action>
                          {update && (
                            <>
                              <Action
                                onSelect={() => open({ mode: "rename", file })}
                              >
                                <Pencil />
                                重命名
                              </Action>
                              <Action
                                onSelect={() =>
                                  open({ mode: "move", files: [file] })
                                }
                              >
                                <FolderInput />
                                移动
                              </Action>
                            </>
                          )}
                          {detach && s3Policies.has(file.policy_id) && (
                            <Action
                              onSelect={() =>
                                open({ mode: "detach", files: [file] })
                              }
                            >
                              <Unlink />
                              取消 S3 关联
                            </Action>
                          )}
                          {remove && (
                            <Action
                              variant="destructive"
                              onSelect={() =>
                                open({ mode: "delete", files: [file] })
                              }
                            >
                              <Trash2 />
                              删除
                            </Action>
                          )}
                        </More>
                      )}
                    </div>
                  )
                })}
              </div>
            )}
            <div className="flex flex-wrap items-center justify-between gap-2 border-t p-3 text-sm text-muted-foreground @xl:px-4">
              <div className="flex items-center gap-2">
                <Choose
                  className="h-8 w-auto"
                  aria-label="每页条数"
                  value={size}
                  onChange={(e) => filter({ page_size: e.target.value })}
                >
                  {[10, 20, 50, 100].map((n) => (
                    <option key={n}>{n}</option>
                  ))}
                </Choose>
                共 {data.total} 条
              </div>
              <div className="flex items-center gap-2">
                <span>
                  {page} / {last}
                </span>
                <Button
                  variant="outline"
                  size="icon-sm"
                  aria-label="上一页"
                  disabled={disabled || page <= 1}
                  onClick={() => filter({ page: String(page - 1) })}
                >
                  <ChevronLeft />
                </Button>
                <Button
                  variant="outline"
                  size="icon-sm"
                  aria-label="下一页"
                  disabled={disabled || page >= last}
                  onClick={() => filter({ page: String(page + 1) })}
                >
                  <ChevronRight />
                </Button>
              </div>
            </div>
          </>
        )}
      </div>
      {!!selected.length && !panel && (
        <SelectionToolbar
          count={selected.length}
          onClear={() => setChecked([])}
        >
          {" "}
          {s3 ? (
            <Button
              variant="ghost"
              disabled={disabled}
              onClick={() => open({ mode: "associate", files: selected })}
            >
              <Link2 />
              关联
            </Button>
          ) : (
            <Button
              variant="ghost"
              title="复制链接"
              onClick={() => void copy(selected)}
            >
              <Copy />
              <span className="sr-only sm:not-sr-only">复制链接</span>
            </Button>
          )}
          {update && (
            <Button
              variant="ghost"
              disabled={disabled}
              title="移动"
              onClick={() => open({ mode: "move", files: selected })}
            >
              <FolderInput />
              <span className="sr-only sm:not-sr-only">移动</span>
            </Button>
          )}
          {detachable.length > 0 && (
            <Button
              variant="ghost"
              disabled={disabled}
              title="取消 S3 关联"
              onClick={() => open({ mode: "detach", files: detachable })}
            >
              <Unlink />
              <span className="sr-only sm:not-sr-only">取消 S3 关联</span>
              {detachable.length !== selected.length && (
                <span className="text-xs">{detachable.length}</span>
              )}
            </Button>
          )}
          {remove && (
            <Button
              variant="ghost"
              className="text-destructive"
              disabled={disabled}
              title="删除"
              onClick={() => open({ mode: "delete", files: selected })}
            >
              <Trash2 />
              <span className="sr-only sm:not-sr-only">删除</span>
            </Button>
          )}
        </SelectionToolbar>
      )}
      {panel && data && (
        <AttachmentDialogs
          key={panel.mode}
          panel={panel}
          open={open}
          client={client}
          props={s3 ? { ...props, can: () => false } : props}
          library={data}
          group={
            s3
              ? destination
              : filters.group === "0"
                ? ""
                : filters.group ||
                  data.admin_group ||
                  (data.admin_policy
                    ? ""
                    : localStorage.getItem(key + ".group")) ||
                  ""
          }
          policy={
            filters.policy ||
            data.admin_policy ||
            localStorage.getItem(key + ".policy") ||
            ""
          }
          uploaded={(policy, group) => {
            localStorage.setItem(key + ".policy", policy)
            localStorage.setItem(key + ".group", group)
            setSearch("")
            filter({ ...empty, group, page_size: filters.page_size })
            open()
          }}
          changed={(action) => {
            if (action.mode === "detach" || action.mode === "associate") {
              const disappears =
                action.mode === "detach" ||
                filters.state === "detached" ||
                filters.state === "new"
              if (
                disappears &&
                page > 1 &&
                action.files.length === files.length
              )
                filter({ page: String(page - 1) })
              setChecked([])
              setFeedback(
                action.mode === "detach"
                  ? "已取消 " +
                      action.files.length +
                      " 个附件的 S3 关联，文件和公开链接已保留。"
                  : "已关联 " + action.files.length + " 个附件。"
              )
            } else if (action.mode === "remove-folder")
              filter({ group: "", policy: "" })
            else if (
              (action.mode === "delete" || action.mode === "move") &&
              action.files.length === files.length &&
              page > 1
            )
              filter({ page: String(page - 1) })
            else setChecked([])
          }}
        />
      )}
    </section>
  )
}
