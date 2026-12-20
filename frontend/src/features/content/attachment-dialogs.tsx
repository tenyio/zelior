import { useEffect, useState } from "react"
import { needsBucketCheck, resolveLinks } from "./share-links"
import {
  Copy,
  Download,
  FileIcon,
  Film,
  FolderInput,
  Music,
  Pencil,
  Trash2,
} from "lucide-react"
import {
  RecordDialog,
  RecordForm,
  DeleteRecordDialog,
} from "@/components/shared/record-dialog"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { PolicyList, PolicyEditor } from "./policy-dialogs"
import { request } from "@/lib/http"
import { Choose, Field, Note } from "./controls"
import {
  type Folder,
  type Attachment,
  type Library,
  fileSize,
  markup,
  shareURL,
  publicURL,
} from "./files"
import { UploadDialog } from "./upload-dialog"
import type { ContentProps, useContent } from "./use-content"

export type Panel =
  | { mode: "upload" | "policies" }
  | { mode: "policy-edit"; provider: "local" | "minio"; row?: Folder }
  | { mode: "folder" | "remove-folder"; policy: boolean; row?: Folder }
  | { mode: "detail" | "rename"; file: Attachment }
  | { mode: "delete" | "move" | "detach" | "associate"; files: Attachment[] }
type Props = {
  panel: Panel
  open: (panel?: Panel) => void
  library: Library
  client: ReturnType<typeof useContent<Library>>
  props: ContentProps
  group: string
  policy: string
  uploaded: (policy: string, group: string) => void
  changed: (panel: Panel) => void
}

export function Preview({
  file,
  large = false,
  grid = false,
  policies,
}: {
  file: Attachment
  large?: boolean
  grid?: boolean
  policies: Folder[]
}) {
  if (file.s3_new) return <FileIcon />
  const url =
    large ||
    !file.media_type.startsWith("image/") ||
    !policies.find((p) => p.id === file.policy_id)?.options.thumbnail
      ? publicURL(file)
      : shareURL(file, policies, 320)
  switch (file.media_type.split("/")[0]) {
    case "image":
      return (
        <img
          alt=""
          loading="lazy"
          className={
            grid
              ? "size-full object-cover transition-opacity group-hover/file:opacity-80"
              : "size-full object-contain"
          }
          src={url}
          onError={(event) => {
            const image = event.currentTarget
            const original = publicURL(file)
            if (image.src !== original) image.src = original
          }}
        />
      )
    case "video":
      return large ? (
        <video className="size-full" src={url} controls preload="metadata" />
      ) : (
        <Film />
      )
    case "audio":
      return large ? (
        <audio className="max-w-full" src={url} controls preload="metadata" />
      ) : (
        <Music />
      )
    default:
      return grid && file.name.includes(".") ? (
        <span className="max-w-full truncate px-2 text-sm font-semibold">
          .{file.name.split(".").pop()}
        </span>
      ) : (
        <FileIcon />
      )
  }
}

function FileDetails({
  token,
  file,
  open,
  library,
  can,
}: {
  token: string
  file: Attachment
  open: Props["open"]
  library: Library
  can: ContentProps["can"]
}) {
  const [feedback, setFeedback] = useState("")
  const policies = library.policies
  const check = !file.s3_new && needsBucketCheck(file, policies)
  const [result, setResult] = useState<{
    file: Attachment
    policies: Folder[]
    url: string
    fallback: boolean
  }>()
  const link =
    result?.file === file && result.policies === policies ? result : undefined
  useEffect(() => {
    if (!check) return
    const controller = new AbortController()
    const { signal } = controller
    resolveLinks([file], policies, token, signal)
      .then(([value]) => {
        if (!signal.aborted) setResult({ file, policies, ...value })
      })
      .catch(() => {
        if (!signal.aborted)
          setResult({ file, policies, url: publicURL(file), fallback: true })
      })
    return () => controller.abort()
  }, [file, policies, check, token])
  return (
    <RecordDialog title="附件详情" onClose={() => open()}>
      <div className="grid h-44 place-items-center overflow-hidden rounded-lg bg-muted text-muted-foreground [grid-template:100%/100%]">
        <Preview file={file} policies={library.policies} large />
      </div>
      <div className="flex items-center gap-2">
        <strong className="min-w-0 flex-1 text-sm wrap-anywhere">
          {file.name}
        </strong>
        {can("content:attachment:update") && (
          <Button
            variant="ghost"
            size="icon"
            title="重命名"
            onClick={() => open({ mode: "rename", file })}
          >
            <Pencil />
          </Button>
        )}
        {!file.s3_new && (
          <Button variant="outline" size="sm" asChild>
            <a download={file.name} href={publicURL(file)}>
              <Download />
              下载
            </a>
          </Button>
        )}
      </div>
      <dl className="grid grid-cols-[5rem_minmax(0,1fr)] gap-y-2 text-sm wrap-anywhere [&_dt]:text-muted-foreground">
        {file.s3_path && (
          <>
            <dt>对象路径</dt>
            <dd>{file.s3_path}</dd>
          </>
        )}
        <dt>文件类型</dt>
        <dd>{file.media_type}</dd>
        <dt>文件大小</dt>
        <dd>{fileSize(file.size_bytes)}</dd>
        <dt>上传者</dt>
        <dd>{file.s3_new ? "未登记" : file.uploader || "已删除用户"}</dd>
        <dt>{file.s3_new ? "修改时间" : "上传时间"}</dt>
        <dd>{new Date(file.created_at).toLocaleString()}</dd>
        <dt>存储策略</dt>
        <dd>{library.policies.find((p) => p.id === file.policy_id)?.name}</dd>
        <dt>分组</dt>
        <dd>
          {file.s3_new
            ? "未登记"
            : (library.groups.find((g) => g.id === file.group_id)?.name ??
              "未分组")}
        </dd>
      </dl>
      {file.s3_new ? (
        <p className="text-sm text-muted-foreground">
          {file.s3_problem || "此文件尚未登记，关联后可通过 Zelior 公开访问。"}
        </p>
      ) : (
        <div className="grid gap-2">
          {link?.fallback && (
            <p className="text-xs text-muted-foreground" role="status">
              未能确认存储桶允许匿名读取，以下链接通过本站公开访问。
            </p>
          )}
          {check && !link ? (
            <span role="status" className="text-sm text-muted-foreground">
              正在检查公开链接…
            </span>
          ) : (
            Object.entries(markup(file, policies, link?.url)).map(
              ([label, value]) => (
                <label
                  key={label}
                  className="grid grid-cols-[5rem_minmax(0,1fr)_auto] items-center text-sm"
                >
                  <span>{label}</span>
                  <Input
                    readOnly
                    value={value}
                    onFocus={(e) => e.target.select()}
                  />
                  <Button
                    variant="ghost"
                    size="icon"
                    aria-label={"复制" + label}
                    onClick={async () => {
                      try {
                        await navigator.clipboard.writeText(value)
                        setFeedback(label + "已复制")
                      } catch {
                        setFeedback("请选中文字手动复制")
                      }
                    }}
                  >
                    <Copy />
                  </Button>
                </label>
              )
            )
          )}
        </div>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <span role="status" className="mr-auto text-xs text-muted-foreground">
          {feedback}
        </span>
        {can("content:attachment:update") && (
          <Button
            variant="outline"
            onClick={() => open({ mode: "move", files: [file] })}
          >
            <FolderInput />
            移动
          </Button>
        )}
        {can("content:attachment:delete") && (
          <Button
            variant="destructive"
            onClick={() => open({ mode: "delete", files: [file] })}
          >
            <Trash2 />
            删除
          </Button>
        )}
      </div>
    </RecordDialog>
  )
}

export function AttachmentDialogs({
  panel,
  open,
  library,
  client,
  props,
  group,
  policy,
  uploaded,
  changed,
}: Props) {
  const { can, token } = props
  const { busy, error, run } = client
  const [deleteFiles, setDeleteFiles] = useState(false)
  function close() {
    open(
      panel.mode === "policy-edit" || ("policy" in panel && panel.policy)
        ? { mode: "policies" }
        : undefined
    )
  }
  function save(path: string, method: "POST" | "PUT" | "DELETE", body: object) {
    void run(async () => {
      await request(path, { method, token, body })
      changed(panel)
      close()
    })
  }
  if (panel.mode === "upload")
    return (
      <UploadDialog
        library={library}
        group={group}
        policy={policy}
        busy={busy}
        error={error}
        close={() => {
          client.reload()
          close()
        }}
        token={token}
        run={run}
        done={uploaded}
      />
    )
  if (panel.mode === "detail")
    return (
      <FileDetails
        token={token}
        open={open}
        file={panel.file}
        can={can}
        library={library}
      />
    )
  if (panel.mode === "policies")
    return (
      <PolicyList
        library={library}
        open={open}
        disabled={busy || client.loading}
      />
    )
  if (panel.mode === "policy-edit")
    return (
      <PolicyEditor
        row={panel.row}
        provider={panel.provider}
        library={library}
        token={token}
        busy={busy}
        error={error}
        close={close}
        save={(body) =>
          save(
            "/storage-policies" + (panel.row ? "/" + panel.row.id : ""),
            panel.row ? "PUT" : "POST",
            body
          )
        }
      />
    )
  const folder = "row" in panel ? panel.row : undefined
  const isPolicy = "policy" in panel && panel.policy
  const folderLabel = isPolicy ? "存储策略" : "分组"
  const folderPath =
    (isPolicy ? "/storage-policies" : "/attachment-groups") +
    (folder ? "/" + folder.id : "")
  const items = (
    "files" in panel ? panel.files : "file" in panel ? [panel.file] : []
  ).map(({ id, version }) => ({ id, version }))
  if (panel.mode === "detach" || panel.mode === "associate") {
    const detach = panel.mode === "detach"
    const destination = library.groups.find((g) => g.id === group)
    const objects = panel.files
      .filter((file) => file.s3_new)
      .map((file) => ({
        policy_id: file.policy_id,
        policy_version: library.policies.find((p) => p.id === file.policy_id)
          ?.version,
        path: file.s3_path,
        etag: file.s3_etag,
      }))
    const title = detach
      ? "取消 S3 关联"
      : objects.length
        ? "关联到附件库"
        : "重新关联"
    return (
      <RecordDialog title={title} busy={busy} onClose={close}>
        <RecordForm
          busy={busy}
          error={error}
          onCancel={close}
          submitLabel={detach ? "确认取消关联" : "确认关联"}
          onSubmit={(e) => {
            e.preventDefault()
            save(
              detach ? "/attachments/detach" : "/s3-associations/associate",
              "POST",
              objects.length
                ? {
                    month: library.month,
                    group_id: group || null,
                    objects,
                    items: items.filter((_, i) => !panel.files[i].s3_new),
                  }
                : { items }
            )
          }}
        >
          <p className="text-sm leading-6 text-muted-foreground">
            {detach
              ? "这 " +
                items.length +
                " 个 S3 附件将从附件库隐藏，文件和公开链接会保留。可在「S3 关联」中恢复。"
              : objects.length
                ? "将关联 " +
                  items.length +
                  " 个文件，其中 " +
                  objects.length +
                  " 个新文件归入「" +
                  (destination?.name ?? (group ? "分组已失效" : "未分组")) +
                  "」，关联后可通过公开链接访问。原有附件保留原分组，桶内文件保持不变。"
                : "这 " +
                  items.length +
                  " 个附件将重新显示在附件库中，分组和公开链接保持不变。"}
          </p>
          {items.length === 1 && (
            <p className="text-sm font-medium wrap-anywhere">
              {panel.files[0].s3_path || panel.files[0].name}
            </p>
          )}
        </RecordForm>
      </RecordDialog>
    )
  }
  if (panel.mode === "delete" || panel.mode === "remove-folder") {
    const files = panel.mode === "delete" ? panel.files : []
    const bulk = !!folder && !isPolicy && folder.count > 0
    return (
      <DeleteRecordDialog
        title={"删除" + (folder ? folderLabel : "附件")}
        name={
          folder?.name ??
          (files.length === 1 ? files[0].name : files.length + " 个附件")
        }
        description={
          folder && !isPolicy && !deleteFiles
            ? "原有附件将移至未分组。"
            : isPolicy
              ? "删除后无法恢复。"
              : "删除的附件及其公开链接将失效。"
        }
        busy={busy}
        confirmationText={deleteFiles ? folder?.name : undefined}
        feedback={
          <>
            {bulk && can("content:attachment:delete") && (
              <label className="flex gap-2 text-sm text-destructive">
                <input
                  type="checkbox"
                  checked={deleteFiles}
                  onChange={(e) => setDeleteFiles(e.target.checked)}
                />
                同时删除组内可见附件（当前 {folder.count} 个）
              </label>
            )}
            <Note error={error} />
          </>
        }
        onCancel={close}
        onConfirm={() =>
          folder
            ? save(folderPath, "DELETE", {
                version: folder.version,
                delete_files: deleteFiles,
                file_count: folder.count,
              })
            : save("/attachments/delete", "POST", { items })
        }
      />
    )
  }
  const moving = panel.mode === "move"
  const rename = panel.mode === "rename"
  const title = moving
    ? "移动 " + items.length + " 个附件"
    : rename
      ? "重命名附件"
      : (folder ? "重命名" : "新建") + folderLabel
  return (
    <RecordDialog title={title} busy={busy} onClose={close}>
      <RecordForm
        busy={busy}
        error={error}
        onCancel={close}
        onSubmit={(e) => {
          e.preventDefault()
          const data = new FormData(e.currentTarget)
          const name = String(data.get("name") ?? "")
          if (moving || rename)
            save(
              "/attachments/move",
              "POST",
              moving
                ? { items, group_id: data.get("group") || null }
                : { items, name }
            )
          else
            save(folderPath, folder ? "PUT" : "POST", {
              name,
              version: folder?.version,
            })
        }}
      >
        {moving ? (
          <Field label="目标分组">
            <Choose
              name="group"
              defaultValue={
                panel.files.length === 1 ? (panel.files[0].group_id ?? "") : ""
              }
            >
              <option value="">未分组</option>
              {library.groups.map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
            </Choose>
          </Field>
        ) : (
          <Field label={rename ? "文件名称" : folderLabel + "名称"}>
            <Input
              name="name"
              required
              maxLength={rename ? 255 : 80}
              defaultValue={rename ? panel.file.name : folder?.name}
            />
          </Field>
        )}
      </RecordForm>
    </RecordDialog>
  )
}
