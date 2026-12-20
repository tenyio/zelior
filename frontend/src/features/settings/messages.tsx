import { SelectionToolbar } from "@/components/shared/selection-toolbar"
import { Checkbox } from "@/components/ui/checkbox"
import { DeleteRecordDialog } from "@/components/shared/record-dialog"
import { useEffect, useState } from "react"
import {
  ArrowLeft,
  Bell,
  CheckCheck,
  ChevronLeft,
  ChevronRight,
  MailOpen,
  Mail,
  Trash2,
  RefreshCw,
} from "lucide-react"
import { PageHeader, HeaderButton } from "@/components/shared/page-header"
import { PageLink } from "@/components/shared/page-link"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { ApiError } from "@/lib/http"
import { navigateToPage, usePageSearch } from "@/lib/page-location"
import { cn } from "@/lib/utils"
import { messagePage } from "./settings-navigation"
import {
  messageHref,
  changeMessages,
  type MessageAction,
  messageTime,
  readMessages,
  useInbox,
  type InboxProps,
} from "./use-inbox"

const pageSize = 20

function inboxHref(status: string, page = 1) {
  const query = new URLSearchParams()
  if (status === "read") query.set("tab", status)
  if (page > 1) query.set("page", String(page))
  return messagePage.href + (query.size ? "?" + query : "")
}

export default function Messages({
  username,
  ...props
}: InboxProps & { username: string }) {
  const search = new URLSearchParams(usePageSearch())
  const status = search.get("tab") === "read" ? "read" : "unread"
  const page = Math.min(
    1000000,
    Math.max(1, parseInt(search.get("page") ?? "", 10) || 1)
  )
  const id = search.get("id") ?? ""
  const query = new URLSearchParams({
    status,
    page: String(page),
    page_size: String(pageSize),
  })
  if (/^[1-9]\d{0,18}$/.test(id)) query.set("selected", id)
  const { token, onExpired } = props
  const [revision, setRevision] = useState(0)
  const { data, error, reload } = useInbox(props, query, revision)
  const [saving, setSaving] = useState(false)
  const [failure, setFailure] = useState("")
  const lastPage = Math.max(1, Math.ceil((data?.total ?? 0) / pageSize))
  const currentPage = Math.min(page, lastPage)
  const selected = data?.selected
  const [checked, setChecked] = useState<string[]>([])
  const [deleting, setDeleting] = useState<string[]>()
  const ids = data?.items.map((item) => item.id) ?? []
  const picked = ids.filter((key) => checked.includes(key))
  const bulkAction = status === "read" ? "unread" : "read"
  const clear = () => setChecked([])
  const unreadID =
    data?.selected && !data.selected.read_at ? data.selected.id : undefined
  // Mark only an explicitly opened detail, including links from the workspace.
  useEffect(() => {
    if (!unreadID) return
    const controller = new AbortController()
    void readMessages(token, { id: unreadID }, controller.signal)
      .then(() => {
        if (!controller.signal.aborted) setRevision((n) => n + 1)
      })
      .catch((reason: unknown) => {
        if (controller.signal.aborted) return
        if (reason instanceof ApiError && reason.status === 401)
          onExpired(token)
        else setFailure("未能标记已读，请重试。")
      })
    return () => controller.abort()
  }, [token, unreadID, onExpired])
  useEffect(() => {
    if (data && page > lastPage && !id)
      navigateToPage(inboxHref(status, lastPage), true)
  }, [data, page, lastPage, id, status])
  async function change(action: MessageAction | "all", targets: string[] = []) {
    if (!data || saving) return
    setSaving(true)
    setFailure("")
    try {
      if (action === "all")
        await readMessages(token, { through_id: data.latest_id })
      else await changeMessages(token, action, targets)
      if (id && targets.includes(id))
        navigateToPage(inboxHref(status, currentPage), true)
      setDeleting(undefined)
      clear()
      setRevision((n) => n + 1)
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 401) onExpired(token)
      else
        setFailure(
          reason instanceof ApiError
            ? reason.message
            : "操作失败，请刷新后重试。"
        )
    } finally {
      setSaving(false)
    }
  }
  return (
    <section
      data-profile-page=""
      className="@container/inbox flex min-h-0 min-w-0 flex-1 flex-col gap-3 p-3 sm:gap-4 sm:p-4"
    >
      <PageHeader
        title={
          <>
            <Bell aria-hidden="true" />
            消息
          </>
        }
        actions={[{ label: "刷新", icon: <RefreshCw />, onClick: reload }]}
      >
        <HeaderButton
          disabled={saving || !data?.unread || !!picked.length}
          onClick={() => void change("all")}
        >
          <CheckCheck />
          全部已读
        </HeaderButton>
      </PageHeader>
      {failure && !deleting && (
        <p role="alert" className="text-sm text-destructive">
          {failure}
        </p>
      )}
      {error ? (
        <div className="surface grid flex-1 place-items-center">
          <Button variant="outline" onClick={reload}>
            {error}
          </Button>
        </div>
      ) : (
        <div
          aria-busy={!data}
          className="surface grid min-h-0 flex-1 grid-cols-1 grid-rows-1 overflow-hidden @min-[42rem]/inbox:grid-cols-[minmax(17rem,32%)_minmax(0,1fr)]"
        >
          <div
            className={cn(
              "min-h-0 min-w-0 flex-col @min-[42rem]/inbox:flex @min-[42rem]/inbox:border-r",
              id ? "hidden" : "flex"
            )}
          >
            <nav
              aria-label="消息状态"
              className="flex shrink-0 gap-1 border-b bg-muted/50 p-1 text-sm"
            >
              <div className="flex shrink-0 items-center justify-center px-2.5">
                <Checkbox
                  aria-label="全选本页消息"
                  disabled={!ids.length || saving}
                  checked={
                    !!ids.length && picked.length === ids.length
                      ? true
                      : picked.length
                        ? "indeterminate"
                        : false
                  }
                  onCheckedChange={(value) => setChecked(value ? ids : [])}
                />
              </div>
              {(["unread", "read"] as const).map((tab) => (
                <PageLink
                  key={tab}
                  href={inboxHref(tab)}
                  onClick={clear}
                  aria-current={tab === status ? "page" : undefined}
                  className={cn(
                    "flex flex-1 items-center justify-center gap-1.5 rounded-md py-1.5 text-muted-foreground hover:text-foreground",
                    tab === status &&
                      "bg-card font-medium text-foreground shadow-xs"
                  )}
                >
                  {tab === "unread" ? "未读" : "已读"}
                  <span
                    className={cn(
                      "rounded-full px-1.5 text-xs tabular-nums",
                      tab === status
                        ? "bg-primary text-primary-foreground"
                        : "bg-muted text-muted-foreground"
                    )}
                  >
                    {data ? data[tab] : "…"}
                  </span>
                </PageLink>
              ))}
            </nav>
            <div
              key={status + page}
              className="min-h-0 flex-1 overflow-y-auto overscroll-contain"
            >
              {!data ? (
                <Skeleton className="m-3 h-16" />
              ) : !data.items.length ? (
                <p className="px-4 py-10 text-center text-sm text-muted-foreground">
                  {status === "read" ? "暂无已读消息" : "暂无未读消息"}
                </p>
              ) : (
                <ul className={cn("divide-y", !!picked.length && "pb-20")}>
                  {data.items.map((item) => (
                    <li
                      key={item.id}
                      className={cn(
                        "flex items-start border-l-2",
                        checked.includes(item.id) || selected?.id === item.id
                          ? "border-primary bg-muted/50"
                          : "border-transparent",
                        "hover:bg-muted/50"
                      )}
                    >
                      <div className="flex shrink-0 pt-3.5 pr-1 pl-3">
                        <Checkbox
                          disabled={saving}
                          aria-label={"选择消息 " + item.title + " " + item.id}
                          checked={checked.includes(item.id)}
                          onCheckedChange={(value) =>
                            setChecked(
                              value
                                ? [...picked, item.id]
                                : picked.filter((key) => key !== item.id)
                            )
                          }
                        />
                      </div>
                      <PageLink
                        href={messageHref(item, page)}
                        onClick={(event) => {
                          if (!picked.length) return
                          event.preventDefault()
                          setChecked(
                            picked.includes(item.id)
                              ? picked.filter((key) => key !== item.id)
                              : [...picked, item.id]
                          )
                        }}
                        aria-current={
                          selected?.id === item.id ? "true" : undefined
                        }
                        className="grid min-w-0 flex-1 gap-1.5 py-3 pr-4 pl-2 text-sm focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
                      >
                        <span className="truncate font-medium">
                          {item.title}
                        </span>
                        <span className="truncate text-xs text-muted-foreground">
                          {item.body}
                        </span>
                        <time
                          className="mt-1 text-xs text-muted-foreground"
                          dateTime={item.created_at}
                        >
                          {messageTime(item.created_at)}
                        </time>
                      </PageLink>
                    </li>
                  ))}
                </ul>
              )}
            </div>
            {data && lastPage > 1 && (
              <div className="flex items-center justify-between border-t px-3 py-2 text-xs text-muted-foreground">
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="上一页"
                  disabled={currentPage <= 1}
                  onClick={() => {
                    clear()
                    navigateToPage(inboxHref(status, currentPage - 1))
                  }}
                >
                  <ChevronLeft />
                </Button>
                {currentPage} / {lastPage}
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label="下一页"
                  disabled={currentPage >= lastPage}
                  onClick={() => {
                    clear()
                    navigateToPage(inboxHref(status, currentPage + 1))
                  }}
                >
                  <ChevronRight />
                </Button>
              </div>
            )}
          </div>
          <article
            key={selected?.id}
            className={cn(
              "min-h-0 min-w-0 flex-col overflow-y-auto overscroll-contain p-4 text-sm wrap-anywhere @min-[42rem]/inbox:flex @min-[42rem]/inbox:p-6",
              id ? "flex" : "hidden"
            )}
          >
            <PageLink
              href={inboxHref(status, currentPage)}
              className="mb-5 inline-flex items-center gap-1 text-muted-foreground @min-[42rem]/inbox:hidden"
            >
              <ArrowLeft className="size-4" />
              返回消息列表
            </PageLink>
            {!data ? (
              <Skeleton className="h-24" />
            ) : selected ? (
              <div className="space-y-5">
                <header className="space-y-2 border-b pb-4">
                  <h2 className="text-base font-semibold">{selected.title}</h2>
                  <time
                    className="text-xs text-muted-foreground"
                    dateTime={selected.created_at}
                  >
                    {new Date(selected.created_at).toLocaleString()}
                  </time>
                </header>
                <p>@{username} 你好，</p>
                {selected.ip_address && (
                  <p>
                    登录 IP 地址{" "}
                    <span className="font-mono">{selected.ip_address}</span>
                  </p>
                )}
                <p className="leading-7 whitespace-pre-wrap">{selected.body}</p>
                <div className="flex flex-wrap gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={saving || !!picked.length}
                    onClick={() =>
                      void change(selected.read_at ? "unread" : "read", [
                        selected.id,
                      ])
                    }
                  >
                    {selected.read_at ? <Mail /> : <MailOpen />}
                    {selected.read_at ? "标为未读" : "标为已读"}
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    className="text-destructive"
                    disabled={saving || !!picked.length}
                    onClick={() => setDeleting([selected.id])}
                  >
                    <Trash2 />
                    删除通知
                  </Button>
                </div>
              </div>
            ) : (
              <div className="m-auto grid justify-items-center gap-2 text-muted-foreground">
                <MailOpen className="size-7" aria-hidden="true" />
                {id
                  ? "消息不存在或已过期"
                  : data.items.length
                    ? "选择一条消息查看详情"
                    : status === "unread"
                      ? "没有未读消息"
                      : "暂无已读消息"}
              </div>
            )}
          </article>
        </div>
      )}
      {!!picked.length && !deleting && (
        <SelectionToolbar count={picked.length} onClear={clear} busy={saving}>
          {" "}
          <Button
            variant="ghost"
            size="sm"
            disabled={saving}
            onClick={() => void change(bulkAction, picked)}
          >
            {status === "read" ? <Mail /> : <MailOpen />}
            {status === "read" ? "标为未读" : "标为已读"}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            className="text-destructive"
            disabled={saving}
            onClick={() => setDeleting(picked)}
          >
            <Trash2 />
            <span className="sr-only sm:not-sr-only">删除通知</span>
          </Button>
        </SelectionToolbar>
      )}
      {deleting && (
        <DeleteRecordDialog
          title="删除通知"
          name={deleting.length + " 条通知"}
          description="删除后无法恢复，不会影响账户的登录记录。"
          busy={saving}
          feedback={
            failure && (
              <p role="alert" className="text-sm text-destructive">
                {failure}
              </p>
            )
          }
          onCancel={() => setDeleting(undefined)}
          onConfirm={() => void change("delete", deleting)}
        />
      )}
    </section>
  )
}
